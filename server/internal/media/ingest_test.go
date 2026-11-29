package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/DoNeft/OmniLibrary/server/internal/jobs"
)

const thousand = 1000

func TestThousandUploadsThenTheSameAgain(t *testing.T) {
	lib, db, dir := newLibrary(t)

	for i := range thousand {
		if _, err := lib.Upload("u", fmt.Sprintf("%d.png", i), bytes.NewReader(pngFile(i))); err != nil {
			t.Fatalf("upload %d: %v", i, err)
		}
	}
	for i := range thousand {
		_, err := lib.Upload("u", fmt.Sprintf("again-%d.png", i), bytes.NewReader(pngFile(i)))
		var dup *DuplicateError
		if !errors.As(err, &dup) {
			t.Fatalf("second upload %d: %v, want a DuplicateError", i, err)
		}
	}

	if n := query[int](t, db, `SELECT COUNT(*) FROM media`); n != thousand {
		t.Errorf("%d rows, want %d", n, thousand)
	}
	if n := len(files(t, dir, "library")); n != thousand {
		t.Errorf("%d files stored, want %d", n, thousand)
	}
	if n := len(files(t, dir, "tmp")); n != 0 {
		t.Errorf("%d files left in tmp", n)
	}
}

// The scan and the hashes go through the real queue and its pool of workers.
func TestThousandExternalFilesAreIndexedAndHashedByTheQueue(t *testing.T) {
	lib, db, _ := newLibrary(t)
	src, dir := newSource(t, lib, db)
	mtime := time.Unix(1_700_000_000, 0)
	const copies = 50
	for i := range thousand + copies {
		// The last 50 files repeat the content of the first 50, in another folder.
		content, folder := pngFile(i), "set"
		if i >= thousand {
			content, folder = pngFile(i-thousand), "copies"
		}
		writeFile(t, filepath.Join(dir, folder, fmt.Sprintf("%d.png", i)), content, mtime)
	}

	queue := jobs.New(db, slog.New(slog.NewTextHandler(io.Discard, nil)), lib.Handlers())
	if err := lib.ScanSource("u", src); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { queue.Run(ctx, 4); close(done) }()
	defer func() { stop(); <-done }()

	deadline := time.Now().Add(60 * time.Second)
	// Without a thumbnailer the probe jobs of the hashed files stay queued.
	for query[int](t, db, `SELECT COUNT(*) FROM jobs WHERE type IN ('scan', 'hash')`) != 0 {
		if time.Now().After(deadline) {
			t.Fatal("the queue did not finish")
		}
		time.Sleep(20 * time.Millisecond)
	}

	if n := query[int](t, db, `SELECT COUNT(*) FROM media`); n != thousand+copies {
		t.Errorf("%d rows, want %d", n, thousand+copies)
	}
	if n := query[int](t, db, `SELECT COUNT(*) FROM media WHERE sha256 IS NULL`); n != 0 {
		t.Errorf("%d files not hashed", n)
	}
	if n := query[int](t, db, `SELECT COUNT(*) FROM media WHERE duplicate_of IS NOT NULL`); n != copies {
		t.Errorf("%d duplicates flagged, want %d", n, copies)
	}
	if n := query[int](t, db, `SELECT COUNT(*) FROM media WHERE status = 'failed'`); n != 0 {
		t.Errorf("%d files failed", n)
	}
}
