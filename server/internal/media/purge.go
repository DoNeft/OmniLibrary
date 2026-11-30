package media

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// PurgeTrash removes for good the media of one user that were put in the trash
// before the given time, and returns how many it removed.
func (l *Library) PurgeTrash(before time.Time, userID string) (int, error) {
	if userID == "" {
		return 0, errors.New("purge the trash: no user") // not "everybody": see PurgeExpired
	}
	return l.purgeTrash(before, userID)
}

// purgeTrash is PurgeTrash for one user, or for every user when userID is
// empty, which only the scheduled purge may ask for. A media that fails is
// skipped and reported: the others still go, and the next purge tries it again.
func (l *Library) purgeTrash(before time.Time, userID string) (int, error) {
	rows, err := l.db.Query(`SELECT id FROM media WHERE deleted_at IS NOT NULL AND deleted_at <= ?
		AND status <> 'excluded' AND (? = '' OR user_id = ?)`, before.Unix(), userID, userID)
	if err != nil {
		return 0, fmt.Errorf("list the trash: %w", err)
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, fmt.Errorf("read the trash: %w", err)
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("list the trash: %w", err)
	}

	purged, errs := 0, []error(nil)
	for _, id := range ids {
		done, err := l.purge(id, before)
		if err != nil {
			errs = append(errs, err)
		} else if done {
			purged++
		}
	}
	return purged, errors.Join(errs...)
}

// purge removes one media from the trash for good, unless it has been restored
// since it was listed.
//
// A managed file goes with its row. An external file is only excluded: its row
// stays, hidden, so that the next scan does not bring it back, and the file
// stays on disk unless its source allows deleting. Either way the media
// leaves the library, so it first hands its place as original to a duplicate.
func (l *Library) purge(id string, before time.Time) (bool, error) {
	tx, err := l.db.Begin()
	if err != nil {
		return false, fmt.Errorf("purge media: %w", err)
	}
	defer tx.Rollback()

	// A write comes first, as handOver requires; and no queued job may give the
	// media a hash or a status once it is gone.
	if _, err := tx.Exec(`DELETE FROM jobs WHERE media_id = ?`, id); err != nil {
		return false, fmt.Errorf("purge media: %w", err)
	}
	var origin string
	var allowDiskDelete bool
	err = tx.QueryRow(`SELECT m.origin, COALESCE(s.allow_disk_delete, 0) FROM media m
		LEFT JOIN sources s ON s.id = m.source_id
		WHERE m.id = ? AND m.deleted_at IS NOT NULL AND m.deleted_at <= ? AND m.status <> 'excluded'`,
		id, before.Unix()).Scan(&origin, &allowDiskDelete)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil // restored, or purged by someone else
	}
	if err != nil {
		return false, fmt.Errorf("purge media: %w", err)
	}
	if err := handOver(tx, id); err != nil {
		return false, err
	}

	var managedFile string
	deleteRow := origin == "managed"
	if origin == "managed" {
		managedFile, err = l.locate(id)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return false, fmt.Errorf("purge media: %w", err)
		}
	} else if allowDiskDelete {
		deleteRow = l.removeExternalFile(id)
	}
	if deleteRow {
		_, err = tx.Exec(`DELETE FROM media WHERE id = ?`, id)
	} else {
		err = exclude(tx, id)
	}
	if err != nil {
		return false, fmt.Errorf("purge media: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("purge media: %w", err)
	}

	// Once the row is gone, a crash or an error here leaves a file that nothing
	// refers to, never a row without its file.
	for _, path := range []string{managedFile, filepath.Join(l.dataDir, "cache", id)} {
		if path == "" {
			continue
		}
		if err := os.RemoveAll(path); err != nil {
			l.log.Warn("remove the files of a purged media", "media", id, "error", stripPath(err))
		}
	}
	return true, nil
}

// removeExternalFile deletes the file of an external media, for a source that
// allows it, and says whether the file is now gone. The folder is resolved
// afresh, with the usual checks, so that a link cannot send the deletion
// outside the source. A link inside the source is removed itself, never its
// target, which is another media.
func (l *Library) removeExternalFile(id string) bool {
	path, err := l.entryPath(id)
	if err == nil {
		err = os.Remove(path)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		l.log.Warn("delete a file of a source", "media", id, "error", stripPath(err))
		return false
	}
	return true
}

// exclude hides a media for good while keeping its row, so that scans skip it.
// The hash goes too: a hash left behind would make the library refuse the same
// content for ever, with the id of a media that cannot be read.
func exclude(tx *sql.Tx, id string) error {
	for _, q := range []string{
		`UPDATE media SET status = 'excluded', sha256 = NULL, duplicate_of = NULL, thumbs_at = NULL, is_favorite = 0 WHERE id = ?`,
		`DELETE FROM media_tags WHERE media_id = ?`,
		`DELETE FROM album_media WHERE media_id = ?`,
		`UPDATE albums SET cover_media_id = NULL WHERE cover_media_id = ?`,
	} {
		if _, err := tx.Exec(q, id); err != nil {
			return err
		}
	}
	return nil
}

// RunTrashPurge purges the expired media when it starts and then every hour,
// until ctx ends. The retention is read each time, so a change of setting
// takes effect.
func (l *Library) RunTrashPurge(ctx context.Context) {
	tick := time.NewTicker(time.Hour)
	defer tick.Stop()
	for {
		n, err := l.PurgeExpired()
		if err != nil {
			l.log.Error("purge the trash", "error", err)
		}
		if n > 0 {
			l.log.Info("purged the trash", "media", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
