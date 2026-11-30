package media

import (
	"fmt"
	"strings"
	"time"
)

// placeholders returns "?,?,?" for n values.
func placeholders(n int) string { return strings.TrimSuffix(strings.Repeat("?,", n), ",") }

// anys turns a list of strings into query arguments.
func anys(list []string) []any {
	out := make([]any, len(list))
	for i, s := range list {
		out[i] = s
	}
	return out
}

// updateMedia runs "UPDATE media SET <set>" on the media of the user that are
// in ids. Ids that are unknown, foreign or excluded are skipped without a
// word: a batch must not tell a client which ids exist. only is an extra
// condition, so that doing a change twice is a no-op.
func (l *Library) updateMedia(userID string, ids []string, set string, setArgs []any, only string) error {
	if len(ids) == 0 {
		return nil
	}
	args := append(setArgs, userID)
	_, err := l.db.Exec(`UPDATE media SET `+set+` WHERE user_id = ? AND status <> 'excluded' AND `+only+
		` AND id IN (`+placeholders(len(ids))+`)`, append(args, anys(ids)...)...)
	if err != nil {
		return fmt.Errorf("update media: %w", err)
	}
	return nil
}

// SetFavorite stars or unstars media.
func (l *Library) SetFavorite(userID string, ids []string, favorite bool) error {
	return l.updateMedia(userID, ids, "is_favorite = ?", []any{favorite}, "1")
}

// Trash moves media to the trash, where they wait for the purge.
func (l *Library) Trash(userID string, ids []string) error {
	return l.updateMedia(userID, ids, "deleted_at = ?", []any{time.Now().Unix()}, "deleted_at IS NULL")
}

// Restore takes media out of the trash.
func (l *Library) Restore(userID string, ids []string) error {
	return l.updateMedia(userID, ids, "deleted_at = NULL", nil, "deleted_at IS NOT NULL")
}
