package media

import (
	"database/sql"
	"errors"
	"fmt"
)

// handOver gives the role of original to one of the duplicates of media id,
// which is about to leave the library. It must run before the row is deleted:
// the unique index allows a single original per content, so letting the
// database null the duplicate_of of several rows at once would fail.
//
// The caller must have started its transaction with a write, not a read:
// a transaction that reads first and writes later fails at once with
// "database is locked" if anyone wrote in between.
func handOver(tx *sql.Tx, id string) error {
	var next string
	err := tx.QueryRow(`SELECT id FROM media WHERE duplicate_of = ? ORDER BY added_at, id LIMIT 1`, id).Scan(&next)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("find a duplicate: %w", err)
	}
	for _, q := range []struct {
		sql  string
		args []any
	}{
		// The leaving original gives up its hash, so that the index has room for the next one.
		{`UPDATE media SET sha256 = NULL WHERE id = ?`, []any{id}},
		{`UPDATE media SET duplicate_of = ? WHERE duplicate_of = ? AND id <> ?`, []any{next, id, next}},
		{`UPDATE media SET duplicate_of = NULL WHERE id = ?`, []any{next}},
	} {
		if _, err := tx.Exec(q.sql, q.args...); err != nil {
			return fmt.Errorf("hand over the original: %w", err)
		}
	}
	return nil
}
