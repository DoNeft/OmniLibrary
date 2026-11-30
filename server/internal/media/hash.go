package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/DoNeft/OmniLibrary/server/internal/jobs"
)

// hash computes the SHA-256 of an external file and flags it as a duplicate if
// the library already holds another file with the same content. Nothing is
// ever deleted: duplicates are only pointed at, for the user to decide.
func (l *Library) hash(ctx context.Context, mediaID string) error {
	file, done, err := l.locateOrMark(mediaID)
	if done || err != nil {
		return err
	}

	sum, err := hashFile(ctx, file)
	if errors.Is(err, fs.ErrNotExist) {
		return l.setStatus(mediaID, "missing")
	}
	if err != nil {
		return fmt.Errorf("hash file: %w", stripPath(err))
	}
	tx, err := l.db.Begin()
	if err != nil {
		return fmt.Errorf("record hash: %w", err)
	}
	defer tx.Rollback()
	// One statement: of two identical files hashed at the same time, the
	// second one sees the first.
	res, err := tx.Exec(`UPDATE media SET sha256 = ?1, duplicate_of = (
			SELECT o.id FROM media o
			WHERE o.user_id = media.user_id AND o.sha256 = ?1 AND o.duplicate_of IS NULL AND o.id <> media.id
		) WHERE id = ?2 AND status <> 'excluded'`, sum, mediaID)
	if err == nil {
		if changed, _ := res.RowsAffected(); changed > 0 { // none: purged while we were reading
			// duplicates get their previews too: the Duplicates screen shows them
			err = jobs.Enqueue(tx, "probe", mediaID, "")
		}
	}
	if err != nil {
		return fmt.Errorf("record hash: %w", err)
	}
	return tx.Commit()
}

func (l *Library) setStatus(mediaID, status string) error {
	if _, err := l.db.Exec(`UPDATE media SET status = ? WHERE id = ? AND status <> 'excluded'`, status, mediaID); err != nil {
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
