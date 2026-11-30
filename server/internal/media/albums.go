package media

import (
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Album is a flat, unordered collection of media.
type Album struct {
	ID, Name     string
	CoverMediaID string // empty: the app shows the first media
	CreatedAt    time.Time
	// MediaCount is what the library shows of the album: the media in the
	// trash and the hidden duplicates are not counted.
	MediaCount int
}

const albumColumns = `id, name, cover_media_id, created_at, (
	SELECT COUNT(*) FROM album_media am JOIN media m ON m.id = am.media_id
	WHERE am.album_id = albums.id AND m.deleted_at IS NULL AND m.status <> 'excluded' AND m.duplicate_of IS NULL)`

func scanAlbum(row interface{ Scan(...any) error }) (Album, error) {
	var a Album
	var cover sql.NullString
	var created int64
	if err := row.Scan(&a.ID, &a.Name, &cover, &created, &a.MediaCount); err != nil {
		return Album{}, err
	}
	a.CoverMediaID, a.CreatedAt = cover.String, time.Unix(created, 0)
	return a, nil
}

// Albums lists the albums of a user, by name.
func (l *Library) Albums(userID string) ([]Album, error) {
	rows, err := l.db.Query(`SELECT `+albumColumns+` FROM albums WHERE user_id = ? ORDER BY name COLLATE NOCASE, id`, userID)
	if err != nil {
		return nil, fmt.Errorf("list albums: %w", err)
	}
	defer rows.Close()
	var list []Album
	for rows.Next() {
		a, err := scanAlbum(rows)
		if err != nil {
			return nil, fmt.Errorf("read album: %w", err)
		}
		list = append(list, a)
	}
	return list, rows.Err()
}

// Album returns one album of the user.
func (l *Library) Album(userID, id string) (Album, error) {
	a, err := scanAlbum(l.db.QueryRow(`SELECT `+albumColumns+` FROM albums WHERE id = ? AND user_id = ?`, id, userID))
	if errors.Is(err, sql.ErrNoRows) {
		return Album{}, ErrNotFound
	}
	if err != nil {
		return Album{}, fmt.Errorf("read album: %w", err)
	}
	return a, nil
}

// CreateAlbum adds an empty album. Two albums may share a name: the import
// looks an album up by name before it makes one.
func (l *Library) CreateAlbum(userID, name string) (Album, error) {
	name, err := cleanLabel(name)
	if err != nil {
		return Album{}, err
	}
	id, err := newID()
	if err != nil {
		return Album{}, err
	}
	if _, err := l.db.Exec(`INSERT INTO albums (id, user_id, name, created_at) VALUES (?, ?, ?, ?)`,
		id, userID, name, time.Now().Unix()); err != nil {
		return Album{}, fmt.Errorf("create album: %w", err)
	}
	return l.Album(userID, id)
}

// UpdateAlbum renames an album, sets its cover, or both; nil leaves a field as
// it is, and an empty cover clears it. A cover must be a media of the album.
func (l *Library) UpdateAlbum(userID, id string, name, cover *string) (Album, error) {
	if err := l.requireOwned("albums", userID, id); err != nil {
		return Album{}, err
	}
	if name != nil {
		clean, err := cleanLabel(*name)
		if err != nil {
			return Album{}, err
		}
		if _, err := l.db.Exec(`UPDATE albums SET name = ? WHERE id = ?`, clean, id); err != nil {
			return Album{}, fmt.Errorf("rename album: %w", err)
		}
	}
	if cover != nil {
		var coverID any // NULL clears the cover
		if *cover != "" {
			var one int
			err := l.db.QueryRow(`SELECT 1 FROM album_media WHERE album_id = ? AND media_id = ?`, id, *cover).Scan(&one)
			if errors.Is(err, sql.ErrNoRows) {
				return Album{}, invalid("the cover must be a media of the album")
			}
			if err != nil {
				return Album{}, fmt.Errorf("check the cover: %w", err)
			}
			coverID = *cover
		}
		if _, err := l.db.Exec(`UPDATE albums SET cover_media_id = ? WHERE id = ?`, coverID, id); err != nil {
			return Album{}, fmt.Errorf("set the cover: %w", err)
		}
	}
	return l.Album(userID, id)
}

// DeleteAlbum removes an album. Its media stay in the library.
func (l *Library) DeleteAlbum(userID, id string) error {
	res, err := l.db.Exec(`DELETE FROM albums WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return fmt.Errorf("delete album: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// AddToAlbum puts media in an album; one that is there already is left alone.
// Unknown, foreign and excluded ids are skipped without a word.
func (l *Library) AddToAlbum(userID, albumID string, ids []string) error {
	if err := l.requireOwned("albums", userID, albumID); err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	_, err := l.db.Exec(`INSERT OR IGNORE INTO album_media (album_id, media_id, added_at)
		SELECT ?, id, ? FROM media WHERE user_id = ? AND status <> 'excluded' AND id IN (`+placeholders(len(ids))+`)`,
		append([]any{albumID, time.Now().Unix(), userID}, anys(ids)...)...)
	if err != nil {
		return fmt.Errorf("add to album: %w", err)
	}
	return nil
}

// RemoveFromAlbum takes media out of an album, and leaves them in the library.
func (l *Library) RemoveFromAlbum(userID, albumID string, ids []string) error {
	if err := l.requireOwned("albums", userID, albumID); err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	// A cover that leaves the album is no cover any more.
	if _, err := l.db.Exec(`UPDATE albums SET cover_media_id = NULL WHERE id = ? AND cover_media_id IN (`+placeholders(len(ids))+`)`,
		append([]any{albumID}, anys(ids)...)...); err != nil {
		return fmt.Errorf("remove from album: %w", err)
	}
	_, err := l.db.Exec(`DELETE FROM album_media WHERE album_id = ? AND media_id IN (`+placeholders(len(ids))+`)`,
		append([]any{albumID}, anys(ids)...)...)
	if err != nil {
		return fmt.Errorf("remove from album: %w", err)
	}
	return nil
}
