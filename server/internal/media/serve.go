package media

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"time"
)

// Get returns what the app is told about one media of the user.
func (l *Library) Get(userID, id string) (Media, error) {
	var m Media
	var width, height, duration, thumbVersion sql.NullInt64
	var sha sql.NullString
	var sortDate int64
	err := l.db.QueryRow(`SELECT id, kind, mime, original_name, size_bytes, sha256, status,
			width, height, duration_ms, sort_date, thumbs_at
		FROM media WHERE id = ? AND user_id = ? AND status <> 'excluded'`, id, userID).
		Scan(&m.ID, &m.Kind, &m.Mime, &m.OriginalName, &m.SizeBytes, &sha, &m.Status,
			&width, &height, &duration, &sortDate, &thumbVersion)
	if errors.Is(err, sql.ErrNoRows) {
		return Media{}, ErrNotFound
	}
	if err != nil {
		return Media{}, fmt.Errorf("read media: %w", err)
	}
	m.SHA256, m.SortDate = sha.String, time.Unix(sortDate, 0)
	m.Width, m.Height = int(width.Int64), int(height.Int64)
	m.DurationMS, m.ThumbVersion = duration.Int64, thumbVersion.Int64
	return m, nil
}

// Original returns the media and the path of its file, for the viewer and
// downloads. The path is resolved afresh on every call: a link in a source
// folder may have been changed since the scan.
func (l *Library) Original(userID, id string) (Media, string, error) {
	m, err := l.Get(userID, id)
	if err != nil {
		return Media{}, "", err
	}
	path, err := l.locate(id)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, ErrOutside) {
		return Media{}, "", ErrNotFound
	}
	return m, path, err
}

// Preview returns the path of a generated picture of a media of the user and
// its version. name is "thumb" or "preview". ErrNotReady means it is still to
// be made, ErrNoPreview that it cannot be.
func (l *Library) Preview(userID, id, name string) (path string, version int64, err error) {
	var status string
	var thumbsAt sql.NullInt64
	err = l.db.QueryRow(`SELECT status, thumbs_at FROM media WHERE id = ? AND user_id = ? AND status <> 'excluded'`,
		id, userID).Scan(&status, &thumbsAt)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return "", 0, ErrNotFound
	case err != nil:
		return "", 0, fmt.Errorf("read media: %w", err)
	case thumbsAt.Valid: // also for a file that has since gone: its tags and previews stay
		return filepath.Join(l.dataDir, "cache", id, name+".webp"), thumbsAt.Int64, nil
	case status == "pending":
		return "", 0, ErrNotReady
	}
	return "", 0, ErrNoPreview
}
