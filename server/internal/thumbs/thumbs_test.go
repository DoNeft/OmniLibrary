package thumbs

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// newFFmpeg skips the test when ffmpeg is not installed: the other tests
// of the project do not need it.
func newFFmpeg(t *testing.T) *FFmpeg {
	t.Helper()
	f, err := New()
	if err != nil {
		t.Skip(err)
	}
	return f
}

// ffmpegRun makes a test file with the ffmpeg of the machine.
func ffmpegRun(t *testing.T, args ...string) {
	t.Helper()
	out, err := exec.Command("ffmpeg", append([]string{"-nostdin", "-v", "error", "-y"}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("ffmpeg %v: %v\n%s", args, err, out)
	}
}

func testFile(t *testing.T, name string, args ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	ffmpegRun(t, append(args, path)...)
	return path
}

// still is a 640x480 test picture; the last argument is the output.
var still = []string{"-f", "lavfi", "-i", "testsrc=size=640x480", "-frames:v", "1"}

// clip is a 3-second 640x480 video.
func clip(extra ...string) []string {
	return append([]string{"-f", "lavfi", "-i", "testsrc=size=640x480:rate=10:duration=3"}, extra...)
}

func TestProbeAndRenderEveryFormat(t *testing.T) {
	f := newFFmpeg(t)
	cases := []struct {
		name  string
		file  string
		w, h  int
		video bool
	}{
		{"jpeg", testFile(t, "a.jpg", still...), 640, 480, false},
		{"png", testFile(t, "a.png", still...), 640, 480, false},
		{"webp", testFile(t, "a.webp", still...), 640, 480, false},
		{"gif", testFile(t, "a.gif", clip()...), 640, 480, false},
		{"avif", testFile(t, "a.avif", still...), 640, 480, false},
		{"mp4", testFile(t, "a.mp4", clip("-c:v", "libx264", "-pix_fmt", "yuv420p")...), 640, 480, true},
		{"mkv", testFile(t, "a.mkv", clip("-c:v", "libx264", "-pix_fmt", "yuv420p")...), 640, 480, true},
		{"webm", testFile(t, "a.webm", clip("-c:v", "libvpx", "-b:v", "1M")...), 640, 480, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			info, err := f.Probe(t.Context(), c.file)
			if err != nil {
				t.Fatal(err)
			}
			if info.Width != c.w || info.Height != c.h {
				t.Errorf("size = %dx%d, want %dx%d", info.Width, info.Height, c.w, c.h)
			}
			if c.video && info.Duration < 2*time.Second {
				t.Errorf("duration = %v", info.Duration)
			}
			dir := t.TempDir()
			thumb, preview := filepath.Join(dir, "thumb.webp"), filepath.Join(dir, "preview.webp")
			// The preview is larger than the original: it must not be enlarged.
			var seek time.Duration
			if c.video {
				seek = info.Duration / 10
			}
			err = f.Render(t.Context(), c.file, seek, Output{thumb, 360}, Output{preview, 1920})
			if err != nil {
				t.Fatal(err)
			}
			if got := size(t, f, thumb); got != [2]int{360, 270} {
				t.Errorf("thumb = %v, want 360x270", got)
			}
			if got := size(t, f, preview); got != [2]int{640, 480} {
				t.Errorf("preview = %v, want 640x480", got)
			}
		})
	}
}

func size(t *testing.T, f *FFmpeg, path string) [2]int {
	t.Helper()
	info, err := f.Probe(t.Context(), path)
	if err != nil {
		t.Fatalf("the output is not a picture: %v", err)
	}
	return [2]int{info.Width, info.Height}
}

// A phone video is stored sideways with a rotation flag: the sizes and the
// pictures must be those of the upright video.
func TestRotatedVideoIsUpright(t *testing.T) {
	f := newFFmpeg(t)
	plain := testFile(t, "plain.mp4", clip("-c:v", "libx264", "-pix_fmt", "yuv420p")...)
	rotated := filepath.Join(t.TempDir(), "rotated.mp4")
	ffmpegRun(t, "-display_rotation", "90", "-i", plain, "-c", "copy", rotated)

	info, err := f.Probe(t.Context(), rotated)
	if err != nil {
		t.Fatal(err)
	}
	if info.Width != 480 || info.Height != 640 {
		t.Errorf("size = %dx%d, want 480x640", info.Width, info.Height)
	}
	thumb := filepath.Join(t.TempDir(), "thumb.webp")
	if err := f.Render(t.Context(), rotated, 300*time.Millisecond, Output{thumb, 360}); err != nil {
		t.Fatal(err)
	}
	if got := size(t, f, thumb); got != [2]int{270, 360} {
		t.Errorf("thumb = %v, want 270x360", got)
	}
}

func TestJPEGWithOrientationIsRenderedUpright(t *testing.T) {
	f := newFFmpeg(t)
	jpeg, err := os.ReadFile(testFile(t, "a.jpg", still...))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "turned.jpg")
	if err := os.WriteFile(path, withEXIF(jpeg, binary.LittleEndian, 6, "2019:07:14 16:45:03"), 0o600); err != nil {
		t.Fatal(err)
	}
	thumb := filepath.Join(t.TempDir(), "thumb.webp")
	if err := f.Render(t.Context(), path, 0, Output{thumb, 360}); err != nil {
		t.Fatal(err)
	}
	if got := size(t, f, thumb); got != [2]int{270, 360} {
		t.Errorf("thumb = %v, want 270x360", got)
	}
}

func TestVideoCreationTime(t *testing.T) {
	f := newFFmpeg(t)
	path := testFile(t, "a.mp4", clip("-c:v", "libx264", "-pix_fmt", "yuv420p", "-metadata", "creation_time=2021-03-04T10:11:12Z")...)
	info, err := f.Probe(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2021, 3, 4, 10, 11, 12, 0, time.UTC); !info.TakenAt.Equal(want) {
		t.Errorf("TakenAt = %v, want %v", info.TakenAt, want)
	}
}

// Damaged and hostile files make an error, never a crash or a hang, and the
// error does not tell where the file is.
func TestDamagedFilesFailCleanly(t *testing.T) {
	f := newFFmpeg(t)
	good, err := os.ReadFile(testFile(t, "a.jpg", still...))
	if err != nil {
		t.Fatal(err)
	}
	mp4, err := os.ReadFile(testFile(t, "a.mp4", clip("-c:v", "libx264", "-pix_fmt", "yuv420p")...))
	if err != nil {
		t.Fatal(err)
	}
	garbage := append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, bytes.Repeat([]byte("not a picture "), 500)...)
	cases := map[string][]byte{
		"empty":              {},
		"garbage with magic": garbage,
		"truncated jpeg":     good[:len(good)/3],
		"truncated mp4":      mp4[:len(mp4)/2],
		"text":               []byte("hello, this is not media\n"),
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "damaged.bin")
			if err := os.WriteFile(path, content, 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := f.Probe(t.Context(), path)
			if err == nil {
				// Some damage only shows when decoding: rendering must fail
				// or give a picture, but not crash.
				err = f.Render(t.Context(), path, 0, Output{filepath.Join(dir, "t.webp"), 360})
			}
			if err != nil && strings.Contains(err.Error(), dir) {
				t.Errorf("the error shows the folder: %v", err)
			}
			if name == "empty" || name == "text" || name == "garbage with magic" {
				if err == nil {
					t.Error("no error")
				}
			}
		})
	}
}

func TestStoppingKillsTheProcess(t *testing.T) {
	f := newFFmpeg(t)
	path := testFile(t, "a.mp4", clip("-c:v", "libx264", "-pix_fmt", "yuv420p")...)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := f.Probe(ctx, path); err == nil {
		t.Error("probe ran after cancellation")
	}
}

// ffmpeg names the output it cannot write: that is a path inside the data
// folder, which must not reach the logs either.
func TestErrorDoesNotShowTheOutputFolder(t *testing.T) {
	f := newFFmpeg(t)
	src := testFile(t, "a.jpg", still...)
	out := filepath.Join(t.TempDir(), "no-such-folder", "thumb.webp")
	err := f.Render(t.Context(), src, 0, Output{out, 360})
	if err == nil {
		t.Fatal("rendered into a folder that does not exist")
	}
	if dir := filepath.Dir(out); strings.Contains(err.Error(), dir) || strings.Contains(err.Error(), filepath.ToSlash(dir)) {
		t.Errorf("the error shows the folder: %v", err)
	}
}
