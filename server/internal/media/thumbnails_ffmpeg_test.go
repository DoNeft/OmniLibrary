package media

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/DoNeft/OmniLibrary/server/internal/thumbs"
)

// realFFmpeg skips the test when ffmpeg is not installed.
func realFFmpeg(t testing.TB) *thumbs.FFmpeg {
	t.Helper()
	ff, err := thumbs.New()
	if err != nil {
		t.Skip(err)
	}
	return ff
}

// makeFile writes a test file with the ffmpeg of the machine and returns it.
func makeFile(t testing.TB, name string, args ...string) []byte {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	out, err := exec.Command("ffmpeg", append(append([]string{"-nostdin", "-v", "error", "-y"}, args...), path)...).CombinedOutput()
	if err != nil {
		t.Fatalf("ffmpeg %s: %v\n%s", name, err, out)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

var (
	stillArgs = []string{"-f", "lavfi", "-i", "testsrc=size=640x480", "-frames:v", "1"}
	clipArgs  = []string{"-f", "lavfi", "-i", "testsrc=size=640x480:rate=10:duration=3"}
	h264      = []string{"-c:v", "libx264", "-pix_fmt", "yuv420p"}
)

// The whole chain with the real ffmpeg: every supported format ends up ready
// with its two pictures, and damaged files end up failed without hurting the
// others or the server.
func TestRealFFmpegOnAFileSet(t *testing.T) {
	lib, db, dir := newLibraryWith(t, realFFmpeg(t))
	jpeg := makeFile(t, "a.jpg", stillArgs...)
	mp4 := makeFile(t, "a.mp4", append(clipArgs, h264...)...)
	valid := map[string][]byte{
		"jpeg": jpeg,
		"png":  makeFile(t, "a.png", stillArgs...),
		"webp": makeFile(t, "a.webp", stillArgs...),
		"gif":  makeFile(t, "a.gif", clipArgs...),
		"avif": makeFile(t, "a.avif", stillArgs...),
		"mp4":  mp4,
		"mkv":  makeFile(t, "a.mkv", append(clipArgs, h264...)...),
		"webm": makeFile(t, "a.webm", append(clipArgs, "-c:v", "libvpx", "-b:v", "1M")...),
	}
	ids := map[string]string{}
	for name, content := range valid {
		ids[name] = upload(t, lib, content).ID
	}
	damaged := map[string][]byte{
		"garbage":        append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte("not a picture "), 400)...),
		"truncated jpeg": jpeg[:len(jpeg)/3],
		"truncated mp4":  mp4[:len(mp4)/2],
	}
	damagedIDs := map[string]string{}
	for name, content := range damaged {
		damagedIDs[name] = upload(t, lib, content).ID
	}

	runQueue(t, lib, db)

	for name, id := range ids {
		m, err := lib.Get("u", id)
		if err != nil {
			t.Fatal(err)
		}
		if m.Status != "ready" || m.Width != 640 || m.Height != 480 {
			t.Errorf("%s: status %s, size %dx%d, want ready 640x480", name, m.Status, m.Width, m.Height)
		}
		for _, v := range []string{"thumb.webp", "preview.webp"} {
			if st, err := os.Stat(filepath.Join(dir, "cache", id, v)); err != nil || st.Size() == 0 {
				t.Errorf("%s %s: %v", name, v, err)
			}
		}
	}
	if m, _ := lib.Get("u", damagedIDs["garbage"]); m.Status != "failed" {
		t.Errorf("garbage: status %s, want failed", m.Status)
	}
	for name, id := range damagedIDs {
		m, _ := lib.Get("u", id)
		if m.Status != "ready" && m.Status != "failed" {
			t.Errorf("%s: status %s, want a verdict", name, m.Status)
		}
		t.Logf("%s: %s", name, m.Status) // ffmpeg may show what is left of a truncated file
	}
	if n := query[int](t, db, `SELECT COUNT(*) FROM jobs WHERE state = 'failed'`); n != 0 {
		t.Errorf("%d jobs failed: a bad file is a verdict, not a failed job", n)
	}
}

// BenchmarkPreviews measures how many photos get their previews per second,
// through the real queue, with the workers the server starts. Run it with:
//
//	go test ./internal/media -run NONE -bench Previews -benchtime 1x
func BenchmarkPreviews(b *testing.B) {
	const photos = 200
	ff := realFFmpeg(b)
	// A 12 MP photo with noise, so that the JPEG is as heavy as a phone's.
	photo := makeFile(b, "p.jpg", "-f", "lavfi", "-i", "testsrc2=size=1000x750", "-frames:v", "1",
		"-vf", "scale=4000:3000:flags=neighbor,noise=alls=40:allf=t", "-q:v", "3")
	for range b.N {
		lib, db, _ := newLibraryWith(b, ff)
		for i := range photos {
			// Trailing bytes give another hash; decoders ignore them.
			upload(b, lib, append(bytes.Clone(photo), []byte(strconv.Itoa(i))...))
		}
		b.ResetTimer()
		runQueue(b, lib, db)
		b.StopTimer()
		if n := query[int](b, db, `SELECT COUNT(*) FROM media WHERE status = 'ready'`); n != photos {
			b.Fatalf("%d photos ready, want %d", n, photos)
		}
		b.ReportMetric(float64(photos)/b.Elapsed().Seconds(), "photos/s")
	}
}
