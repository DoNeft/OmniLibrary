package media

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/DoNeft/OmniLibrary/server/internal/jobs"
	"github.com/DoNeft/OmniLibrary/server/internal/thumbs"
)

// fakeThumbnailer answers the same for every file and writes tiny pictures, so
// that the chain of jobs is tested without ffmpeg.
type fakeThumbnailer struct {
	mu        sync.Mutex
	info      thumbs.Info
	probeErr  error
	renderErr error
	rendered  int
	seek      time.Duration
	sides     []int
}

func (f *fakeThumbnailer) Probe(context.Context, string) (thumbs.Info, error) {
	return f.info, f.probeErr
}

func (f *fakeThumbnailer) Render(_ context.Context, _ string, seek time.Duration, outs ...thumbs.Output) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rendered++
	f.seek = seek
	f.sides = f.sides[:0]
	for _, o := range outs {
		f.sides = append(f.sides, o.LongSide)
	}
	if f.renderErr != nil {
		return f.renderErr
	}
	for _, o := range outs {
		if err := os.WriteFile(o.Path, []byte("RIFFwebp"), 0o600); err != nil {
			return err
		}
	}
	return nil
}

func picture() thumbs.Info { return thumbs.Info{Width: 800, Height: 600} }

// runQueue works until no job is left to do, with the real queue.
func runQueue(t testing.TB, lib *Library, db *sql.DB) {
	t.Helper()
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		jobs.New(db, slog.New(slog.NewTextHandler(io.Discard, nil)), lib.Handlers()).Run(ctx, max(1, runtime.NumCPU()-1)) // as many workers as the server starts
		close(done)
	}()
	defer func() { stop(); <-done }()
	deadline := time.Now().Add(5 * time.Minute)
	for query[int](t, db, `SELECT COUNT(*) FROM jobs WHERE state IN ('queued', 'running')`) != 0 {
		if time.Now().After(deadline) {
			t.Fatal("the queue did not finish")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func upload(t testing.TB, lib *Library, content []byte) Media {
	t.Helper()
	m, err := lib.Upload("u", "x", bytes.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// mp4File sniffs as a video.
func mp4File(n int) []byte {
	return append([]byte("\x00\x00\x00\x18ftypisom"), []byte("video number "+string(rune('a'+n)))...)
}

// jpegWithEXIF sniffs as a JPEG and carries a shooting date and an orientation
// (the file stops at the start of its image data: nothing decodes it here).
func jpegWithEXIF(orientation uint16, date string) []byte {
	var t bytes.Buffer
	put := func(vs ...any) {
		for _, v := range vs {
			binary.Write(&t, binary.LittleEndian, v)
		}
	}
	t.WriteString("II")
	put(uint16(42), uint32(8))
	put(uint16(2))
	put(uint16(0x0112), uint16(3), uint32(1), orientation, uint16(0))
	put(uint16(0x8769), uint16(4), uint32(1), uint32(38))
	put(uint32(0), uint16(1))
	put(uint16(0x9003), uint16(2), uint32(len(date)+1), uint32(56), uint32(0))
	t.WriteString(date + "\x00")
	segment := append([]byte("Exif\x00\x00"), t.Bytes()...)
	out := []byte{0xFF, 0xD8, 0xFF, 0xE1, byte((len(segment) + 2) >> 8), byte(len(segment) + 2)}
	return append(append(out, segment...), 0xFF, 0xDA, 0, 2)
}

func TestUploadQueuesOneProbeAndADuplicateQueuesNone(t *testing.T) {
	lib, db, _ := newLibrary(t)
	first := upload(t, lib, pngFile(1))
	if _, err := lib.Upload("u", "again.png", bytes.NewReader(pngFile(1))); err == nil {
		t.Fatal("the duplicate was accepted")
	}
	if n := query[int](t, db, `SELECT COUNT(*) FROM jobs WHERE type = 'probe' AND media_id = ?`, first.ID); n != 1 {
		t.Errorf("%d probe jobs for the media, want 1", n)
	}
	if n := query[int](t, db, `SELECT COUNT(*) FROM jobs`); n != 1 {
		t.Errorf("%d jobs, want 1", n)
	}
}

func TestProbeThenThumbsMakeAMediaReady(t *testing.T) {
	fake := &fakeThumbnailer{info: picture()}
	lib, db, dir := newLibraryWith(t, fake)
	m := upload(t, lib, pngFile(1))

	runQueue(t, lib, db)

	if got := query[string](t, db, `SELECT status FROM media WHERE id = ?`, m.ID); got != "ready" {
		t.Fatalf("status = %q, want ready", got)
	}
	got, err := lib.Get("u", m.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Width != 800 || got.Height != 600 || got.DurationMS != 0 || got.ThumbVersion == 0 {
		t.Errorf("media = %+v", got)
	}
	if want := time.Unix(query[int64](t, db, `SELECT added_at FROM media WHERE id = ?`, m.ID), 0); !got.SortDate.Equal(want) {
		t.Errorf("sort date = %v, want the day it was added (%v)", got.SortDate, want)
	}
	cache := filepath.Join(dir, "cache", m.ID)
	for _, name := range []string{"thumb.webp", "preview.webp"} {
		if _, err := os.Stat(filepath.Join(cache, name)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if n := len(files(t, dir, filepath.Join("cache", m.ID))); n != 2 {
		t.Errorf("%d files in the cache folder, want the 2 pictures and no leftover", n)
	}
	if len(fake.sides) != 2 || fake.sides[0] != 360 || fake.sides[1] != 1920 {
		t.Errorf("sizes asked = %v, want 360 and 1920", fake.sides)
	}
	if n := query[int](t, db, `SELECT COUNT(*) FROM jobs`); n != 0 {
		t.Errorf("%d jobs left", n)
	}
}

func TestVideoPreviewIsTakenTenPercentIn(t *testing.T) {
	fake := &fakeThumbnailer{info: thumbs.Info{Width: 1920, Height: 1080, Duration: 20 * time.Second}}
	lib, db, _ := newLibraryWith(t, fake)
	m := upload(t, lib, mp4File(1))

	runQueue(t, lib, db)

	if fake.seek != 2*time.Second {
		t.Errorf("seek = %v, want 2s", fake.seek)
	}
	if got, _ := lib.Get("u", m.ID); got.DurationMS != 20000 || got.Status != "ready" {
		t.Errorf("media = %+v", got)
	}
}

func TestShootingDateAndOrientationOfAJPEG(t *testing.T) {
	// ffprobe says 640x480; the photo is stored on its side (orientation 6).
	fake := &fakeThumbnailer{info: thumbs.Info{Width: 640, Height: 480}}
	lib, db, _ := newLibraryWith(t, fake)
	m := upload(t, lib, jpegWithEXIF(6, "2019:07:14 16:45:03"))

	runQueue(t, lib, db)

	got, err := lib.Get("u", m.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Width != 480 || got.Height != 640 {
		t.Errorf("size = %dx%d, want the upright 480x640", got.Width, got.Height)
	}
	want := time.Date(2019, 7, 14, 16, 45, 3, 0, time.UTC)
	if !got.SortDate.Equal(want) {
		t.Errorf("sort date = %v, want the shooting date %v", got.SortDate, want)
	}
	if n := query[int64](t, db, `SELECT taken_at FROM media WHERE id = ?`, m.ID); n != want.Unix() {
		t.Errorf("taken_at = %d", n)
	}
}

func TestPictureWithTooManyPixelsIsNotDecoded(t *testing.T) {
	fake := &fakeThumbnailer{info: thumbs.Info{Width: 20000, Height: 20000}}
	lib, db, _ := newLibraryWith(t, fake)
	m := upload(t, lib, pngFile(1))

	runQueue(t, lib, db)

	if got := query[string](t, db, `SELECT status FROM media WHERE id = ?`, m.ID); got != "failed" {
		t.Errorf("status = %q, want failed", got)
	}
	if fake.rendered != 0 {
		t.Error("ffmpeg was asked to decode it")
	}
}

func TestMediaWithoutPreviewStaysStoredAndIsNotRetried(t *testing.T) {
	fake := &fakeThumbnailer{info: picture(), renderErr: errors.New("ffmpeg failed: invalid data")}
	lib, db, dir := newLibraryWith(t, fake)
	m := upload(t, lib, pngFile(1))

	runQueue(t, lib, db)

	if got := query[string](t, db, `SELECT status FROM media WHERE id = ?`, m.ID); got != "failed" {
		t.Errorf("status = %q, want failed", got)
	}
	if fake.rendered != 1 {
		t.Errorf("rendered %d times: the same answer is not worth asking again", fake.rendered)
	}
	if _, _, err := lib.Preview("u", m.ID, "thumb"); !errors.Is(err, ErrNoPreview) {
		t.Errorf("preview error = %v, want ErrNoPreview", err)
	}
	if _, path, err := lib.Original("u", m.ID); err != nil {
		t.Errorf("the original must stay available: %v", err)
	} else if _, err := os.Stat(path); err != nil {
		t.Error(err)
	}
	if n := len(files(t, dir, filepath.Join("cache", m.ID))); n != 0 {
		t.Errorf("%d files left in the cache folder", n)
	}
}

// A shutdown during a job is not a verdict on the file.
func TestStoppingDuringAJobKeepsTheMediaPending(t *testing.T) {
	fake := &fakeThumbnailer{info: picture(), renderErr: context.Canceled}
	lib, db, _ := newLibraryWith(t, fake)
	m := upload(t, lib, pngFile(1))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if err := lib.renderThumbs(ctx, m.ID); !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want the cancellation, so that the job is queued again", err)
	}
	if got := query[string](t, db, `SELECT status FROM media WHERE id = ?`, m.ID); got != "pending" {
		t.Errorf("status = %q, want pending", got)
	}
}

func TestVanishedFileIsMarkedMissing(t *testing.T) {
	lib, db, dir := newLibraryWith(t, &fakeThumbnailer{info: picture()})
	m := upload(t, lib, pngFile(1))
	for _, f := range files(t, dir, "library") {
		os.Remove(f)
	}

	runQueue(t, lib, db)

	if got := query[string](t, db, `SELECT status FROM media WHERE id = ?`, m.ID); got != "missing" {
		t.Errorf("status = %q, want missing", got)
	}
}

func TestPreviewsOfAnotherUserOrNotReadyAreRefused(t *testing.T) {
	fake := &fakeThumbnailer{info: picture()}
	lib, db, _ := newLibraryWith(t, fake)
	m := upload(t, lib, pngFile(1))

	if _, _, err := lib.Preview("u", m.ID, "thumb"); !errors.Is(err, ErrNotReady) {
		t.Errorf("before the jobs ran: %v, want ErrNotReady", err)
	}
	runQueue(t, lib, db)
	if _, version, err := lib.Preview("u", m.ID, "preview"); err != nil || version == 0 {
		t.Errorf("after: version %d, error %v", version, err)
	}
	if _, _, err := lib.Preview("someone else", m.ID, "thumb"); !errors.Is(err, ErrNotFound) {
		t.Errorf("another user: %v, want ErrNotFound", err)
	}
	if _, _, err := lib.Original("someone else", m.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("another user's original: %v, want ErrNotFound", err)
	}
}

func TestExternalFileGoesThroughHashProbeAndThumbs(t *testing.T) {
	fake := &fakeThumbnailer{info: picture()}
	lib, db, _ := newLibraryWith(t, fake)
	src, dir := newSource(t, lib, db)
	mtime := time.Unix(1_700_000_000, 0)
	writeFile(t, filepath.Join(dir, "a.png"), pngFile(1), mtime)
	writeFile(t, filepath.Join(dir, "copy.png"), pngFile(1), mtime) // a duplicate gets previews too

	if err := lib.ScanSource("u", src); err != nil {
		t.Fatal(err)
	}
	runQueue(t, lib, db)

	if n := query[int](t, db, `SELECT COUNT(*) FROM media WHERE status = 'ready' AND width = 800`); n != 2 {
		t.Errorf("%d media ready, want 2", n)
	}
	if got := query[int64](t, db, `SELECT sort_date FROM media LIMIT 1`); got != mtime.Unix() {
		t.Errorf("sort_date = %d, want the file's date %d", got, mtime.Unix())
	}

	// An edit makes the old previews stale: they are not served until remade.
	writeFile(t, filepath.Join(dir, "a.png"), pngFile(2), mtime.Add(time.Hour))
	id := query[string](t, db, `SELECT id FROM media WHERE rel_path = 'a.png'`)
	if err := lib.scan(t.Context(), src); err != nil {
		t.Fatal(err)
	}
	if _, _, err := lib.Preview("u", id, "thumb"); !errors.Is(err, ErrNotReady) {
		t.Errorf("after an edit: %v, want ErrNotReady", err)
	}
}

func TestWithoutAThumbnailerProbeJobsAreNotHandled(t *testing.T) {
	lib, _, _ := newLibrary(t)
	h := lib.Handlers()
	if _, ok := h["probe"]; ok {
		t.Error("probe is handled without ffmpeg")
	}
	if _, ok := h["thumbs"]; ok {
		t.Error("thumbs is handled without ffmpeg")
	}
}
