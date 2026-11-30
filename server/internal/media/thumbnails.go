package media

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"time"

	"github.com/DoNeft/OmniLibrary/server/internal/jobs"
	"github.com/DoNeft/OmniLibrary/server/internal/thumbs"
)

const (
	thumbSide   = 360  // longer side of the grid thumbnail, in pixels
	previewSide = 1920 // longer side of the preview shown in the viewer

	// maxPixels refuses a picture before ffmpeg opens it: decoding takes about
	// 3 bytes a pixel in a process of its own, so this is some 1 GiB. It lets
	// through the 200 MP photos of today's phones.
	maxPixels = 250_000_000
)

var (
	// ErrNotReady means the previews of the media are still to be made.
	ErrNotReady = errors.New("preview not ready")
	// ErrNoPreview means they could not be made: the file stays available.
	ErrNoPreview = errors.New("no preview available")
)

// Thumbnailer reads and renders media. The only implementation is ffmpeg's,
// in the thumbs package; the interface lets the job chain be tested without it.
type Thumbnailer interface {
	Probe(ctx context.Context, path string) (thumbs.Info, error)
	Render(ctx context.Context, path string, seek time.Duration, outs ...thumbs.Output) error
}

// probe records the size, duration and date of a media, then queues its
// previews. The size is checked here, before anything decodes the picture.
func (l *Library) probe(ctx context.Context, id string) error {
	path, done, err := l.locateOrMark(id)
	if done || err != nil {
		return err
	}
	var kind, mime string
	err = l.db.QueryRow(`SELECT kind, mime FROM media WHERE id = ?`, id).Scan(&kind, &mime)
	if err != nil {
		return fmt.Errorf("find media: %w", err)
	}

	info, err := l.thumbs.Probe(ctx, path)
	if err != nil {
		return l.giveUp(ctx, id, "probe", err)
	}
	if info.Width*info.Height > maxPixels {
		return l.giveUp(ctx, id, "probe", errors.New("picture too large"))
	}

	takenAt := info.TakenAt
	if mime == "image/jpeg" {
		// A damaged EXIF block only costs the date and the orientation.
		if ex, err := readEXIF(path); err == nil {
			if !ex.TakenAt.IsZero() {
				takenAt = ex.TakenAt
			}
			if ex.Orientation >= 5 { // the photo is stored on its side
				info.Width, info.Height = info.Height, info.Width
			}
		}
	}
	var duration, taken any
	if kind == KindVideo {
		duration = info.Duration.Milliseconds()
	}
	if !takenAt.IsZero() {
		taken = takenAt.Unix()
	}

	tx, err := l.db.Begin()
	if err != nil {
		return fmt.Errorf("record probe: %w", err)
	}
	defer tx.Rollback()
	// sort_date: the shooting date, else the date of the file, else the day it was added.
	res, err := tx.Exec(`UPDATE media SET width = ?1, height = ?2, duration_ms = ?3, taken_at = ?4,
			sort_date = COALESCE(?4, file_mtime, added_at) WHERE id = ?5 AND status <> 'excluded'`,
		info.Width, info.Height, duration, taken, id)
	if err == nil {
		if changed, _ := res.RowsAffected(); changed > 0 { // none: purged while we were probing
			err = jobs.Enqueue(tx, "thumbs", id, "")
		}
	}
	if err != nil {
		return fmt.Errorf("record probe: %w", err)
	}
	return tx.Commit()
}

func readEXIF(path string) (thumbs.EXIF, error) {
	f, err := os.Open(path)
	if err != nil {
		return thumbs.EXIF{}, err
	}
	defer f.Close()
	return thumbs.ReadEXIF(f)
}

// renderThumbs writes the two previews of a media, then marks it ready. Each
// file is written under a temporary name and moved into place, so that a
// request never reads half a picture.
func (l *Library) renderThumbs(ctx context.Context, id string) error {
	path, done, err := l.locateOrMark(id)
	if done || err != nil {
		return err
	}
	var kind string
	var durationMS sql.NullInt64
	if err := l.db.QueryRow(`SELECT kind, duration_ms FROM media WHERE id = ?`, id).Scan(&kind, &durationMS); err != nil {
		return fmt.Errorf("find media: %w", err)
	}
	var seek time.Duration
	if kind == KindVideo { // 10 % in: the first frame of a video is often black
		seek = time.Duration(durationMS.Int64) * time.Millisecond / 10
	}

	dir := filepath.Join(l.dataDir, "cache", id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create cache folder: %w", err)
	}
	names := []string{"thumb", "preview"}
	sides := []int{thumbSide, previewSide}
	var outs []thumbs.Output
	for i, name := range names {
		outs = append(outs, thumbs.Output{Path: filepath.Join(dir, name+".tmp.webp"), LongSide: sides[i]})
	}
	defer func() {
		for _, o := range outs {
			os.Remove(o.Path) // fails harmlessly once the file has been moved
		}
	}()

	if err := l.thumbs.Render(ctx, path, seek, outs...); err != nil {
		return l.giveUp(ctx, id, "render", err)
	}
	for i, name := range names {
		if err := os.Rename(outs[i].Path, filepath.Join(dir, name+".webp")); err != nil {
			return fmt.Errorf("store %s: %w", name, err)
		}
	}
	_, err = l.db.Exec(`UPDATE media SET status = 'ready', thumbs_at = ? WHERE id = ? AND status <> 'excluded'`, time.Now().Unix(), id)
	if err != nil {
		return fmt.Errorf("mark media ready: %w", err)
	}
	return nil
}

// giveUp marks a media whose previews cannot be made as failed. The file
// stays stored and downloadable. Trying again would give the same answer, so
// the job ends here, unless the server is stopping: then the job must run again.
func (l *Library) giveUp(ctx context.Context, id, step string, cause error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	l.log.Warn("no preview for this media", "media", id, "step", step, "error", cause)
	return l.setStatus(id, "failed")
}

// locate returns the real path of the file of a media: under the library
// folder or the source folder it belongs to, with links resolved and the
// result checked again, whichever way the client or the disk changed. The
// errors are ErrNotFound (no such media), fs.ErrNotExist (file gone) and
// ErrOutside (a link now leads away from the folder).
func (l *Library) locate(id string) (string, error) {
	root, rel, err := l.folderOf(id)
	if err != nil {
		return "", err
	}
	return resolveUnder(root, rel)
}

// entryPath is where the media itself is listed in its folder. It differs from
// locate for a link inside a source: locate follows the link to its target,
// while the entry is the link, which is what deleting "the file" must remove.
// The folder that holds the entry is resolved and checked as usual.
func (l *Library) entryPath(id string) (string, error) {
	root, rel, err := l.folderOf(id)
	if err != nil {
		return "", err
	}
	dir, err := resolveUnder(root, path.Dir(rel))
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, path.Base(rel)), nil
}

// folderOf returns the media folder (managed library or source), with its
// symbolic links resolved, and the path of the media under it.
func (l *Library) folderOf(id string) (root, rel string, err error) {
	var origin string
	var sourcePath sql.NullString
	err = l.db.QueryRow(`SELECT m.origin, m.rel_path, s.path FROM media m
		LEFT JOIN sources s ON s.id = m.source_id WHERE m.id = ?`, id).Scan(&origin, &rel, &sourcePath)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", ErrNotFound
	}
	if err != nil {
		return "", "", fmt.Errorf("find file: %w", err)
	}
	folder := filepath.Join(l.dataDir, "library")
	if origin == "external" {
		folder = sourcePath.String
	}
	root, err = filepath.EvalSymlinks(folder)
	if err != nil {
		// Not wrapped: a vanished folder must not read as a vanished file.
		return "", "", fmt.Errorf("media folder unavailable: %v", stripPath(err))
	}
	return root, rel, nil
}

// locateOrMark is locate for the jobs: a media that is gone ends the job, and
// a file that is gone or has moved out of its folder is marked as such.
func (l *Library) locateOrMark(id string) (path string, done bool, err error) {
	path, err = l.locate(id)
	switch {
	case errors.Is(err, ErrNotFound): // removed since the job was queued
		return "", true, nil
	case errors.Is(err, fs.ErrNotExist):
		return "", true, l.setStatus(id, "missing")
	case errors.Is(err, ErrOutside):
		return "", true, l.setStatus(id, "failed")
	case err != nil:
		return "", false, err
	}
	return path, false, nil
}
