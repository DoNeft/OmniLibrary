package media

import (
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

const maxLabelRunes = 64

// ErrExists means the name is taken by another tag of the user.
var ErrExists = errors.New("already exists")

var colorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// Tag is a label the user puts on media.
type Tag struct {
	ID, Name, Color string
}

// cleanLabel trims a tag or album name and refuses one that is empty, too
// long or made of control characters.
func cleanLabel(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > maxLabelRunes || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return "", invalid("a name has 1 to %d characters and no control character", maxLabelRunes)
	}
	return name, nil
}

func isUnique(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}

// requireOwned returns ErrNotFound unless the row of table (a constant of this
// package) belongs to the user.
func (l *Library) requireOwned(table, userID, id string) error {
	var one int
	err := l.db.QueryRow(`SELECT 1 FROM `+table+` WHERE id = ? AND user_id = ?`, id, userID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("find %s: %w", table, err)
	}
	return nil
}

// Tags lists the tags of a user, by name.
func (l *Library) Tags(userID string) ([]Tag, error) {
	rows, err := l.db.Query(`SELECT id, name, color FROM tags WHERE user_id = ? ORDER BY name_key`, userID)
	if err != nil {
		return nil, fmt.Errorf("list tags: %w", err)
	}
	defer rows.Close()
	var list []Tag
	for rows.Next() {
		var t Tag
		if err := rows.Scan(&t.ID, &t.Name, &t.Color); err != nil {
			return nil, fmt.Errorf("read tag: %w", err)
		}
		list = append(list, t)
	}
	return list, rows.Err()
}

// CreateTag adds a tag. Names are unique for a user without regard to case.
func (l *Library) CreateTag(userID, name, color string) (Tag, error) {
	name, err := cleanLabel(name)
	if err != nil {
		return Tag{}, err
	}
	if !colorPattern.MatchString(color) {
		return Tag{}, invalid("a color is # and six hexadecimal digits")
	}
	id, err := newID()
	if err != nil {
		return Tag{}, err
	}
	_, err = l.db.Exec(`INSERT INTO tags (id, user_id, name, name_key, color) VALUES (?, ?, ?, ?, ?)`,
		id, userID, name, strings.ToLower(name), color)
	if isUnique(err) {
		return Tag{}, ErrExists
	}
	if err != nil {
		return Tag{}, fmt.Errorf("create tag: %w", err)
	}
	return Tag{ID: id, Name: name, Color: color}, nil
}

// UpdateTag changes the name, the color or both; nil leaves a field as it is.
func (l *Library) UpdateTag(userID, id string, name, color *string) (Tag, error) {
	if err := l.requireOwned("tags", userID, id); err != nil {
		return Tag{}, err
	}
	if name != nil {
		clean, err := cleanLabel(*name)
		if err != nil {
			return Tag{}, err
		}
		_, err = l.db.Exec(`UPDATE tags SET name = ?, name_key = ? WHERE id = ?`, clean, strings.ToLower(clean), id)
		if isUnique(err) {
			return Tag{}, ErrExists
		}
		if err != nil {
			return Tag{}, fmt.Errorf("rename tag: %w", err)
		}
	}
	if color != nil {
		if !colorPattern.MatchString(*color) {
			return Tag{}, invalid("a color is # and six hexadecimal digits")
		}
		if _, err := l.db.Exec(`UPDATE tags SET color = ? WHERE id = ?`, *color, id); err != nil {
			return Tag{}, fmt.Errorf("recolor tag: %w", err)
		}
	}
	var t Tag
	err := l.db.QueryRow(`SELECT id, name, color FROM tags WHERE id = ?`, id).Scan(&t.ID, &t.Name, &t.Color)
	if err != nil {
		return Tag{}, fmt.Errorf("read tag: %w", err)
	}
	return t, nil
}

// DeleteTag removes a tag from every media. The media stay.
func (l *Library) DeleteTag(userID, id string) error {
	res, err := l.db.Exec(`DELETE FROM tags WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return fmt.Errorf("delete tag: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// TagMedia puts a tag on media; a media that has it already is left alone.
// Unknown, foreign and excluded ids are skipped without a word.
func (l *Library) TagMedia(userID, tagID string, ids []string) error {
	if err := l.requireOwned("tags", userID, tagID); err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	_, err := l.db.Exec(`INSERT OR IGNORE INTO media_tags (media_id, tag_id)
		SELECT id, ? FROM media WHERE user_id = ? AND status <> 'excluded' AND id IN (`+placeholders(len(ids))+`)`,
		append([]any{tagID, userID}, anys(ids)...)...)
	if err != nil {
		return fmt.Errorf("tag media: %w", err)
	}
	return nil
}

// UntagMedia takes a tag off media.
func (l *Library) UntagMedia(userID, tagID string, ids []string) error {
	if err := l.requireOwned("tags", userID, tagID); err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	_, err := l.db.Exec(`DELETE FROM media_tags WHERE tag_id = ? AND media_id IN (`+placeholders(len(ids))+`)`,
		append([]any{tagID}, anys(ids)...)...)
	if err != nil {
		return fmt.Errorf("untag media: %w", err)
	}
	return nil
}

// MediaTags returns the ids of the tags of one media, in the order of the names.
func (l *Library) MediaTags(userID, mediaID string) ([]string, error) {
	rows, err := l.db.Query(`SELECT t.id FROM media_tags mt JOIN tags t ON t.id = mt.tag_id
		WHERE mt.media_id = ? AND t.user_id = ? ORDER BY t.name_key`, mediaID, userID)
	if err != nil {
		return nil, fmt.Errorf("list the tags of a media: %w", err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("read tag id: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
