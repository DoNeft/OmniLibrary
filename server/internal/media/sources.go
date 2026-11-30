package media

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/DoNeft/OmniLibrary/server/internal/jobs"
)

var (
	ErrNotFound    = errors.New("not found")
	ErrInvalidPath = errors.New("invalid folder")
)

// Source is an external folder, indexed in place and never modified.
type Source struct {
	ID              string
	Label           string
	Path            string
	LastScanAt      time.Time // zero until the first scan ends
	AllowDiskDelete bool
}

// AddSource registers a folder of the server and queues its first scan. The
// path is the one thing a client may send that names a place on the disk, so
// it is checked hard: absolute, no "..", an existing folder, and not
// overlapping the data folder or another source, or the library would index
// itself, or the same files twice.
func (l *Library) AddSource(userID, label, path string) (Source, error) {
	root, err := l.checkSourcePath(userID, path)
	if err != nil {
		return Source{}, err
	}
	if label = strings.TrimSpace(label); label == "" {
		label = filepath.Base(root)
	}
	src := Source{Label: cleanName(label), Path: root}
	if src.ID, err = newID(); err != nil {
		return Source{}, err
	}

	tx, err := l.db.Begin()
	if err != nil {
		return Source{}, fmt.Errorf("add source: %w", err)
	}
	defer tx.Rollback()
	_, err = tx.Exec(`INSERT INTO sources (id, user_id, label, path) VALUES (?, ?, ?, ?)`, src.ID, userID, src.Label, src.Path)
	if err != nil {
		return Source{}, fmt.Errorf("add source: %w", err)
	}
	if err := jobs.Enqueue(tx, "scan", "", src.ID); err != nil {
		return Source{}, err
	}
	return src, tx.Commit()
}

// checkSourcePath returns the path with its symbolic links resolved, or
// ErrInvalidPath. The reasons are in the message and never repeat the path.
func (l *Library) checkSourcePath(userID, path string) (string, error) {
	invalid := func(reason string) error { return fmt.Errorf("%w: %s", ErrInvalidPath, reason) }
	if !filepath.IsAbs(path) {
		return "", invalid("the path must be absolute")
	}
	for _, part := range strings.FieldsFunc(path, func(r rune) bool { return r == '/' || r == '\\' }) {
		if part == ".." {
			return "", invalid("the path must not contain \"..\"")
		}
	}
	root, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", invalid("the folder does not exist")
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return "", invalid("the path is not a folder")
	}

	data, err := filepath.Abs(l.dataDir)
	if err == nil {
		data, err = filepath.EvalSymlinks(data)
	}
	if err != nil {
		return "", fmt.Errorf("resolve the data folder: %w", stripPath(err))
	}
	if within(root, data) || within(data, root) {
		return "", invalid("the folder overlaps the server's data folder")
	}

	existing, err := l.Sources(userID)
	if err != nil {
		return "", err
	}
	for _, s := range existing {
		if within(root, s.Path) || within(s.Path, root) {
			return "", invalid("the folder overlaps an existing source")
		}
	}
	return root, nil
}

// Sources lists the folders of a user, oldest first.
func (l *Library) Sources(userID string) ([]Source, error) {
	rows, err := l.db.Query(`SELECT id, label, path, last_scan_at, allow_disk_delete FROM sources
		WHERE user_id = ? ORDER BY rowid`, userID)
	if err != nil {
		return nil, fmt.Errorf("list sources: %w", err)
	}
	defer rows.Close()
	var list []Source
	for rows.Next() {
		var s Source
		var scanned *int64
		if err := rows.Scan(&s.ID, &s.Label, &s.Path, &scanned, &s.AllowDiskDelete); err != nil {
			return nil, fmt.Errorf("read source: %w", err)
		}
		if scanned != nil {
			s.LastScanAt = time.Unix(*scanned, 0)
		}
		list = append(list, s)
	}
	return list, rows.Err()
}

// DeleteSource makes the library forget a folder and what was indexed from it.
// The files stay where they are.
func (l *Library) DeleteSource(userID, id string) error {
	tx, err := l.db.Begin()
	if err != nil {
		return fmt.Errorf("delete source: %w", err)
	}
	defer tx.Rollback()

	// The duplicates of the source go first: nothing points at them. Then each
	// original that has duplicates elsewhere hands its role over. Both steps
	// matter because the cascade below would otherwise null duplicate_of on
	// all the copies of an original, which the unique index forbids. This
	// first statement is a write, see handOver.
	_, err = tx.Exec(`DELETE FROM media WHERE source_id = ? AND user_id = ? AND duplicate_of IS NOT NULL`, id, userID)
	if err != nil {
		return fmt.Errorf("delete duplicates of the source: %w", err)
	}
	originals, err := originalsWithDuplicates(tx, id, userID)
	if err != nil {
		return err
	}
	for _, original := range originals {
		if err := handOver(tx, original); err != nil {
			return err
		}
	}

	res, err := tx.Exec(`DELETE FROM sources WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return fmt.Errorf("delete source: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return tx.Commit()
}

// originalsWithDuplicates lists the media of a source that other media point at.
func originalsWithDuplicates(tx *sql.Tx, sourceID, userID string) ([]string, error) {
	rows, err := tx.Query(`SELECT id FROM media WHERE source_id = ? AND user_id = ?
		AND EXISTS (SELECT 1 FROM media d WHERE d.duplicate_of = media.id)`, sourceID, userID)
	if err != nil {
		return nil, fmt.Errorf("list originals of the source: %w", err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("read original: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// ScanSource queues a new scan of a folder.
func (l *Library) ScanSource(userID, id string) error {
	var found bool
	err := l.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM sources WHERE id = ? AND user_id = ?)`, id, userID).Scan(&found)
	if err != nil {
		return fmt.Errorf("find source: %w", err)
	}
	if !found {
		return ErrNotFound
	}
	return jobs.Enqueue(l.db, "scan", "", id)
}

// SetAllowDiskDelete says whether purging a media of the source also deletes
// its file from the folder. It is off when a source is added: the server
// otherwise never writes to a source.
func (l *Library) SetAllowDiskDelete(userID, id string, allow bool) (Source, error) {
	res, err := l.db.Exec(`UPDATE sources SET allow_disk_delete = ? WHERE id = ? AND user_id = ?`, allow, id, userID)
	if err != nil {
		return Source{}, fmt.Errorf("update source: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Source{}, ErrNotFound
	}
	list, err := l.Sources(userID)
	if err != nil {
		return Source{}, err
	}
	for _, s := range list {
		if s.ID == id {
			return s, nil
		}
	}
	return Source{}, ErrNotFound
}
