// Package jobs is the persistent work queue: scans, hashes, probes and
// thumbnails. Jobs live in SQLite, so a restart, even a brutal one, loses nothing.
package jobs

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"
)

// maxAttempts is how many times a job may start before it is given up on.
const maxAttempts = 3

// Job is a unit of work about a media or a source (the other id is empty).
type Job struct {
	ID       int64
	Type     string
	MediaID  string
	SourceID string
}

// Handler does the work of one type of job. An error makes the job retry, up
// to maxAttempts; it must not contain full file paths, as it ends up in logs.
type Handler func(ctx context.Context, j Job) error

// Queue runs the jobs of a database with a pool of workers.
type Queue struct {
	db       *sql.DB
	log      *slog.Logger
	handlers map[string]Handler
	claimSQL string
	poll     time.Duration // how long an idle worker waits before looking again
}

// New prepares a queue that runs the types of job it has a handler for. Jobs
// of any other type stay queued, so that a feature missing today (no ffmpeg)
// picks its work up as soon as it is there.
func New(db *sql.DB, log *slog.Logger, handlers map[string]Handler) *Queue {
	quoted := make([]string, 0, len(handlers))
	for typ := range handlers {
		quoted = append(quoted, "'"+strings.ReplaceAll(typ, "'", "''")+"'")
	}
	claimSQL := `UPDATE jobs SET state = 'running', attempts = attempts + 1
		WHERE id = (SELECT id FROM jobs WHERE state = 'queued' AND type IN (` + strings.Join(quoted, ",") + `) ORDER BY id LIMIT 1)
		RETURNING id, type, media_id, source_id, attempts`
	return &Queue{db: db, log: log, handlers: handlers, claimSQL: claimSQL, poll: time.Second}
}

// Execer is a *sql.DB or a *sql.Tx, so that a job can be queued in the same
// transaction as the rows it is about: both exist or neither does.
type Execer interface {
	Exec(query string, args ...any) (sql.Result, error)
}

// Enqueue adds a job unless the same one is already waiting or running.
func Enqueue(ex Execer, typ, mediaID, sourceID string) error {
	_, err := ex.Exec(`INSERT OR IGNORE INTO jobs (type, media_id, source_id, created_at) VALUES (?, ?, ?, ?)`,
		typ, nullIfEmpty(mediaID), nullIfEmpty(sourceID), time.Now().Unix())
	if err != nil {
		return fmt.Errorf("enqueue %s: %w", typ, err)
	}
	return nil
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// Run works through the queue with the given number of workers until ctx is
// cancelled, then waits for them to stop.
func (q *Queue) Run(ctx context.Context, workers int) {
	// Jobs still marked running belong to a process that died. One that has
	// already used all its attempts is not run again: it may be what killed us.
	_, err := q.db.Exec(`UPDATE jobs SET
			state = CASE WHEN attempts >= ? THEN 'failed' ELSE 'queued' END,
			error = CASE WHEN attempts >= ? THEN 'interrupted too many times' END
		WHERE state = 'running'`, maxAttempts, maxAttempts)
	if err != nil {
		q.log.Error("recover running jobs", "error", err)
	}

	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() { defer wg.Done(); q.work(ctx) }()
	}
	wg.Wait()
}

func (q *Queue) work(ctx context.Context) {
	for ctx.Err() == nil {
		j, attempts, err := q.claim()
		switch {
		case errors.Is(err, sql.ErrNoRows):
			select {
			case <-ctx.Done():
			case <-time.After(q.poll):
			}
		case err != nil:
			q.log.Error("claim job", "error", err)
			time.Sleep(q.poll)
		default:
			q.finish(j, attempts, q.handle(ctx, j))
		}
	}
}

// claim takes the oldest waiting job in one statement, so that two workers
// cannot get the same one.
func (q *Queue) claim() (j Job, attempts int, err error) {
	var media, source sql.NullString
	err = q.db.QueryRow(q.claimSQL).Scan(&j.ID, &j.Type, &media, &source, &attempts)
	j.MediaID, j.SourceID = media.String, source.String
	return j, attempts, err
}

func (q *Queue) handle(ctx context.Context, j Job) error {
	return q.handlers[j.Type](ctx, j)
}

func (q *Queue) finish(j Job, attempts int, err error) {
	var dbErr error
	switch {
	case err == nil:
		_, dbErr = q.db.Exec(`DELETE FROM jobs WHERE id = ?`, j.ID)
	case errors.Is(err, context.Canceled):
		// Interrupted by a shutdown, not by a fault: the attempt does not count.
		_, dbErr = q.db.Exec(`UPDATE jobs SET state = 'queued', attempts = attempts - 1 WHERE id = ?`, j.ID)
	case attempts >= maxAttempts:
		q.log.Error("job failed", "type", j.Type, "job", j.ID, "error", err)
		_, dbErr = q.db.Exec(`UPDATE jobs SET state = 'failed', error = ? WHERE id = ?`, err.Error(), j.ID)
	default:
		q.log.Warn("job will be retried", "type", j.Type, "job", j.ID, "error", err)
		_, dbErr = q.db.Exec(`UPDATE jobs SET state = 'queued', error = ? WHERE id = ?`, err.Error(), j.ID)
	}
	if dbErr != nil {
		q.log.Error("update job", "job", j.ID, "error", dbErr)
	}
}
