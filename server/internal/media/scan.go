package media

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/DoNeft/OmniLibrary/server/internal/jobs"
)

const scanBatch = 500 // rows written per transaction

// Handlers are the jobs this package runs, for the job queue.
func (l *Library) Handlers() map[string]jobs.Handler {
	return map[string]jobs.Handler{
		"scan": func(ctx context.Context, j jobs.Job) error { return l.scan(ctx, j.SourceID) },
		"hash": func(ctx context.Context, j jobs.Job) error { return l.hash(ctx, j.MediaID) },
	}
}

type knownFile struct {
	id     string
	size   int64
	mtime  int64
	status string
}

// change is a file to add to the library, or to index again after an edit.
type change struct {
	id    string
	isNew bool
	rel   string
	name  string
	typ   Type
	size  int64
	mtime int64
}

// scan compares a source folder with what the library knows of it: new files
// are added, edited ones are reset, and the ones that disappeared are marked
// missing (their row, tags and album places stay). Only changed files are
// opened. Each added or reset file gets a hash job, queued in the same
// transaction as its row, so a crash cannot leave a file nobody will hash.
func (l *Library) scan(ctx context.Context, sourceID string) error {
	var userID, path string
	err := l.db.QueryRow(`SELECT user_id, path FROM sources WHERE id = ?`, sourceID).Scan(&userID, &path)
	if errors.Is(err, sql.ErrNoRows) {
		return nil // removed since the job was queued
	}
	if err != nil {
		return fmt.Errorf("find source: %w", err)
	}
	root, err := filepath.EvalSymlinks(path)
	if err != nil {
		return fmt.Errorf("source folder unavailable: %w", stripPath(err))
	}
	known, err := l.knownFiles(sourceID)
	if err != nil {
		return err
	}

	var batch []change
	var added, edited, ignored int
	complete := true // false once part of the tree could not be read
	flush := func() error {
		err := l.record(userID, sourceID, batch)
		batch = batch[:0]
		return err
	}
	walkErr := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil { // unreadable entry: skip it, but then absence proves nothing
			complete = false
			l.log.Warn("scan: cannot read an entry", "source", sourceID, "error", stripPath(err))
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if p == root {
			return nil
		}
		if isHidden(d.Name()) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		file, ok := l.regularFile(root, p, d)
		if !ok {
			if !d.IsDir() {
				ignored++
			}
			return nil
		}
		info, err := os.Stat(file)
		if err != nil || !info.Mode().IsRegular() {
			ignored++
			return nil
		}

		c := change{rel: rel, name: d.Name(), size: info.Size(), mtime: info.ModTime().Unix()}
		k, exists := known[rel]
		if exists && k.status == "excluded" {
			delete(known, rel)
			return nil
		}
		if exists && k.status != "missing" && k.size == c.size && k.mtime == c.mtime {
			delete(known, rel)
			return nil
		}
		typ, ok := sniffFile(file)
		if !ok {
			ignored++
			return nil
		}
		c.typ = typ
		if exists {
			c.id, edited = k.id, edited+1
			delete(known, rel)
		} else {
			c.isNew, added = true, added+1
			if c.id, err = newID(); err != nil {
				return err
			}
		}
		batch = append(batch, c)
		if len(batch) >= scanBatch {
			return flush()
		}
		return nil
	})
	if walkErr != nil {
		return fmt.Errorf("scan folder: %w", stripPath(walkErr))
	}
	if err := flush(); err != nil {
		return err
	}

	missing := 0
	if complete {
		if missing, err = l.markMissing(known); err != nil {
			return err
		}
	}
	if _, err := l.db.Exec(`UPDATE sources SET last_scan_at = ? WHERE id = ?`, time.Now().Unix(), sourceID); err != nil {
		return fmt.Errorf("record scan: %w", err)
	}
	l.log.Info("scan finished", "source", sourceID, "added", added, "changed", edited, "missing", missing, "ignored", ignored)
	return nil
}

// regularFile returns the path to read for an entry, or false if it is not a
// file we may index. A symbolic link is followed only to a file that is still
// inside the source: whatever it points to elsewhere is none of our business.
// Links to folders are not followed, which also rules out loops.
func (l *Library) regularFile(root, p string, d fs.DirEntry) (string, bool) {
	switch {
	case d.Type().IsRegular():
		return p, true
	case d.Type()&fs.ModeSymlink != 0:
		target, err := filepath.EvalSymlinks(p)
		if err != nil || !within(root, target) {
			return "", false
		}
		return target, true
	}
	return "", false
}

func isHidden(name string) bool {
	return strings.HasPrefix(name, ".") || strings.EqualFold(name, "desktop.ini") || strings.EqualFold(name, "Thumbs.db")
}

func sniffFile(path string) (Type, bool) {
	f, err := os.Open(path)
	if err != nil {
		return Type{}, false
	}
	defer f.Close()
	head := make([]byte, HeadSize)
	n, _ := io.ReadFull(f, head)
	return Sniff(head[:n])
}

func (l *Library) knownFiles(sourceID string) (map[string]knownFile, error) {
	rows, err := l.db.Query(`SELECT id, rel_path, size_bytes, ifnull(file_mtime, 0), status FROM media WHERE source_id = ?`, sourceID)
	if err != nil {
		return nil, fmt.Errorf("list indexed files: %w", err)
	}
	defer rows.Close()
	known := map[string]knownFile{}
	for rows.Next() {
		var k knownFile
		var rel string
		if err := rows.Scan(&k.id, &rel, &k.size, &k.mtime, &k.status); err != nil {
			return nil, fmt.Errorf("read indexed file: %w", err)
		}
		known[rel] = k
	}
	return known, rows.Err()
}

// record writes a batch of changes and their hash jobs in one transaction.
func (l *Library) record(userID, sourceID string, batch []change) error {
	if len(batch) == 0 {
		return nil
	}
	tx, err := l.db.Begin()
	if err != nil {
		return fmt.Errorf("record files: %w", err)
	}
	defer tx.Rollback()
	now := time.Now().Unix()
	for _, c := range batch {
		if c.isNew {
			_, err = tx.Exec(`INSERT INTO media (id, user_id, kind, mime, origin, source_id, rel_path, original_name, size_bytes, sort_date, added_at, file_mtime)
				VALUES (?, ?, ?, ?, 'external', ?, ?, ?, ?, ?, ?, ?)`,
				c.id, userID, c.typ.Kind, c.typ.Mime, sourceID, c.rel, c.name, c.size, c.mtime, now, c.mtime)
		} else {
			_, err = tx.Exec(`UPDATE media SET kind = ?, mime = ?, size_bytes = ?, file_mtime = ?, sort_date = ?, taken_at = NULL,
				sha256 = NULL, duplicate_of = NULL, status = 'pending' WHERE id = ?`,
				c.typ.Kind, c.typ.Mime, c.size, c.mtime, c.mtime, c.id)
		}
		if err == nil {
			err = jobs.Enqueue(tx, "hash", c.id, "")
		}
		if err != nil {
			return fmt.Errorf("record file: %w", err)
		}
	}
	return tx.Commit()
}

// markMissing flags the rows whose file was not seen by the scan.
func (l *Library) markMissing(unseen map[string]knownFile) (int, error) {
	tx, err := l.db.Begin()
	if err != nil {
		return 0, fmt.Errorf("mark missing files: %w", err)
	}
	defer tx.Rollback()
	n := 0
	for _, k := range unseen {
		if k.status == "missing" || k.status == "excluded" {
			continue
		}
		if _, err := tx.Exec(`UPDATE media SET status = 'missing' WHERE id = ?`, k.id); err != nil {
			return 0, fmt.Errorf("mark missing file: %w", err)
		}
		n++
	}
	return n, tx.Commit()
}

// hash computes the SHA-256 of an external file and flags it as a duplicate if
// the library already holds another file with the same content. Nothing is
// ever deleted: duplicates are only pointed at, for the user to decide.
func (l *Library) hash(ctx context.Context, mediaID string) error {
	var relPath, sourcePath string
	err := l.db.QueryRow(`SELECT m.rel_path, s.path FROM media m JOIN sources s ON s.id = m.source_id
		WHERE m.id = ? AND m.origin = 'external'`, mediaID).Scan(&relPath, &sourcePath)
	if errors.Is(err, sql.ErrNoRows) {
		return nil // removed since the job was queued
	}
	if err != nil {
		return fmt.Errorf("find file: %w", err)
	}
	root, err := filepath.EvalSymlinks(sourcePath)
	if err != nil {
		return fmt.Errorf("source folder unavailable: %w", stripPath(err))
	}
	file, err := resolveUnder(root, relPath)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return l.setStatus(mediaID, "missing")
	case errors.Is(err, ErrOutside): // a link was changed to point out of the source after the scan
		return l.setStatus(mediaID, "failed")
	case err != nil:
		return fmt.Errorf("find file: %w", err)
	}

	sum, err := hashFile(ctx, file)
	if errors.Is(err, fs.ErrNotExist) {
		return l.setStatus(mediaID, "missing")
	}
	if err != nil {
		return fmt.Errorf("hash file: %w", stripPath(err))
	}
	// One statement: of two identical files hashed at the same time, the
	// second one sees the first.
	_, err = l.db.Exec(`UPDATE media SET sha256 = ?1, duplicate_of = (
			SELECT o.id FROM media o
			WHERE o.user_id = media.user_id AND o.sha256 = ?1 AND o.duplicate_of IS NULL AND o.id <> media.id
		) WHERE id = ?2`, sum, mediaID)
	if err != nil {
		return fmt.Errorf("record hash: %w", err)
	}
	return nil
}

func (l *Library) setStatus(mediaID, status string) error {
	if _, err := l.db.Exec(`UPDATE media SET status = ? WHERE id = ?`, status, mediaID); err != nil {
		return fmt.Errorf("set status: %w", err)
	}
	return nil
}

// hashFile reads the file in chunks, so that a shutdown does not wait for a
// 4 GiB video to be read to the end.
func hashFile(ctx context.Context, path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	sum := sha256.New()
	buf := make([]byte, 1<<20)
	for {
		n, err := f.Read(buf)
		sum.Write(buf[:n])
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if errors.Is(err, io.EOF) {
			return hex.EncodeToString(sum.Sum(nil)), nil
		}
		if err != nil {
			return "", err
		}
	}
}
