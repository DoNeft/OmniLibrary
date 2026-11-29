package jobs

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DoNeft/OmniLibrary/server/internal/store"
)

// newDB returns a database holding one source, the target of the test jobs.
func newDB(t *testing.T) (db *sql.DB, sourceID string) {
	t.Helper()
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, q := range []string{
		`INSERT INTO users (id, name, password_hash, created_at) VALUES ('u', 'u', 'x', 0)`,
		`INSERT INTO sources (id, user_id, label, path) VALUES ('s', 'u', 'l', '/p')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	return db, "s"
}

func newQueue(db *sql.DB, handlers map[string]Handler) *Queue {
	q := New(db, slog.New(slog.NewTextHandler(io.Discard, nil)), handlers)
	q.poll = 5 * time.Millisecond
	return q
}

// runUntil starts the workers and stops them when cond holds.
func runUntil(t *testing.T, q *Queue, workers int, cond func() bool) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { q.Run(ctx, workers); close(done) }()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			cancel()
			t.Fatal("timed out waiting for the jobs")
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	<-done
}

func count(t *testing.T, db *sql.DB, where string) int {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM jobs WHERE ` + where).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestRunsAndDeletesFinishedJobs(t *testing.T) {
	db, src := newDB(t)
	var ran atomic.Int32
	q := newQueue(db, map[string]Handler{"scan": func(_ context.Context, j Job) error {
		if j.SourceID != src {
			t.Errorf("job source = %q, want %q", j.SourceID, src)
		}
		ran.Add(1)
		return nil
	}})
	if err := Enqueue(db, "scan", "", src); err != nil {
		t.Fatal(err)
	}
	runUntil(t, q, 2, func() bool { return ran.Load() == 1 && count(t, db, "1") == 0 })
}

func TestEnqueueTwiceKeepsOneLiveJob(t *testing.T) {
	db, src := newDB(t)
	for range 2 {
		if err := Enqueue(db, "scan", "", src); err != nil {
			t.Fatal(err)
		}
	}
	if n := count(t, db, "1"); n != 1 {
		t.Errorf("%d jobs queued, want 1", n)
	}
}

func TestFailingJobIsRetriedThenKept(t *testing.T) {
	db, src := newDB(t)
	var tries atomic.Int32
	q := newQueue(db, map[string]Handler{"scan": func(context.Context, Job) error {
		tries.Add(1)
		return errors.New("disk on fire")
	}})
	if err := Enqueue(db, "scan", "", src); err != nil {
		t.Fatal(err)
	}
	runUntil(t, q, 1, func() bool { return count(t, db, "state = 'failed'") == 1 })

	if tries.Load() != maxAttempts {
		t.Errorf("handler ran %d times, want %d", tries.Load(), maxAttempts)
	}
	var msg string
	db.QueryRow(`SELECT error FROM jobs`).Scan(&msg)
	if msg != "disk on fire" {
		t.Errorf("error = %q", msg)
	}
}

// A type without handler (a feature that is not available, like ffmpeg) is
// left alone, not failed: it must run once the feature is there.
func TestJobsWithoutHandlerStayQueued(t *testing.T) {
	db, src := newDB(t)
	var ran atomic.Int32
	q := newQueue(db, map[string]Handler{"scan": func(context.Context, Job) error { ran.Add(1); return nil }})
	if err := Enqueue(db, "scan", "", src); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO jobs (type, source_id, created_at) VALUES ('probe', ?, 0)`, src); err != nil {
		t.Fatal(err)
	}
	runUntil(t, q, 1, func() bool { return ran.Load() == 1 })
	time.Sleep(50 * time.Millisecond) // time for a wrong claim of the other job
	if n := count(t, db, "type = 'probe' AND state = 'queued' AND attempts = 0"); n != 1 {
		t.Errorf("the job without handler was touched")
	}
}

// A killed server leaves jobs in 'running': they must run again, unless they
// already used all their attempts, which hints that the job itself kills us.
func TestRunningJobsAfterACrash(t *testing.T) {
	db, src := newDB(t)
	_, err := db.Exec(`INSERT INTO jobs (type, source_id, state, attempts, created_at) VALUES
		('scan', ?, 'running', 1, 0), ('other', ?, 'running', ?, 0)`, src, src, maxAttempts)
	if err != nil {
		t.Fatal(err)
	}
	var ran atomic.Int32
	q := newQueue(db, map[string]Handler{"scan": func(context.Context, Job) error { ran.Add(1); return nil }})
	runUntil(t, q, 1, func() bool { return ran.Load() == 1 && count(t, db, "state = 'failed'") == 1 })
}

func TestStoppingDoesNotSpendAnAttempt(t *testing.T) {
	db, src := newDB(t)
	started := make(chan struct{})
	q := newQueue(db, map[string]Handler{"scan": func(ctx context.Context, _ Job) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}})
	if err := Enqueue(db, "scan", "", src); err != nil {
		t.Fatal(err)
	}
	runUntil(t, q, 1, func() bool {
		select {
		case <-started:
			return true
		default:
			return false
		}
	})
	if n := count(t, db, "state = 'queued' AND attempts = 0"); n != 1 {
		t.Errorf("the interrupted job is not back in the queue untouched")
	}
}
