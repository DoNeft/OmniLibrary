package media

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/DoNeft/OmniLibrary/server/internal/store"
)

// newLibrary returns a library over a fresh data folder with one user, "u",
// and no thumbnailer.
func newLibrary(t *testing.T) (*Library, *sql.DB, string) {
	t.Helper()
	return newLibraryWith(t, nil)
}

func newLibraryWith(t testing.TB, tn Thumbnailer) (*Library, *sql.DB, string) {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(`INSERT INTO users (id, name, password_hash, created_at) VALUES ('u', 'u', 'x', 0)`); err != nil {
		t.Fatal(err)
	}
	lib, err := New(db, dir, slog.New(slog.NewTextHandler(io.Discard, nil)), tn)
	if err != nil {
		t.Fatal(err)
	}
	return lib, db, dir
}

// pngFile is a file that sniffs as a PNG; a different n gives different content.
func pngFile(n int) []byte {
	return []byte(fmt.Sprintf("\x89PNG\r\n\x1a\nfile number %d", n))
}

func hashOf(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// files lists the regular files under dir/sub.
func files(t *testing.T, dir, sub string) []string {
	t.Helper()
	var list []string
	err := filepath.WalkDir(filepath.Join(dir, sub), func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			list = append(list, p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func TestUploadStoresTheFile(t *testing.T) {
	lib, db, dir := newLibrary(t)
	content := pngFile(1)

	m, err := lib.Upload("u", `C:\Users\someone\holiday.PNG`, bytes.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}
	if m.Kind != KindImage || m.Mime != "image/png" || m.SHA256 != hashOf(content) || m.SizeBytes != int64(len(content)) {
		t.Errorf("media = %+v", m)
	}
	if m.OriginalName != "holiday.PNG" {
		t.Errorf("original name = %q, want the base name only", m.OriginalName)
	}

	var rel, status string
	var addedAt, sortDate int64
	err = db.QueryRow(`SELECT rel_path, status, added_at, sort_date FROM media WHERE id = ?`, m.ID).Scan(&rel, &status, &addedAt, &sortDate)
	if err != nil {
		t.Fatal(err)
	}
	if want := m.ID[:2] + "/" + m.ID[2:4] + "/" + m.ID + ".png"; rel != want {
		t.Errorf("rel_path = %q, want %q (the extension comes from the sniffed type)", rel, want)
	}
	if status != "pending" || sortDate != addedAt {
		t.Errorf("status = %q, sort_date = %d, added_at = %d", status, sortDate, addedAt)
	}
	got, err := os.ReadFile(filepath.Join(dir, "library", filepath.FromSlash(rel)))
	if err != nil || !bytes.Equal(got, content) {
		t.Errorf("stored file differs: %v", err)
	}
}

func TestUploadOfADuplicateReturnsTheExistingID(t *testing.T) {
	lib, _, dir := newLibrary(t)
	first, err := lib.Upload("u", "a.png", bytes.NewReader(pngFile(1)))
	if err != nil {
		t.Fatal(err)
	}

	_, err = lib.Upload("u", "copy.png", bytes.NewReader(pngFile(1)))
	var dup *DuplicateError
	if !errors.As(err, &dup) || dup.ID != first.ID {
		t.Fatalf("err = %v, want a DuplicateError for %s", err, first.ID)
	}
	if n := len(files(t, dir, "library")); n != 1 {
		t.Errorf("%d files in the library, want 1", n)
	}
	if n := len(files(t, dir, "tmp")); n != 0 {
		t.Errorf("%d files left in tmp", n)
	}
}

func TestSimultaneousUploadsOfTheSameFileStoreItOnce(t *testing.T) {
	lib, db, dir := newLibrary(t)
	const n = 8
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = lib.Upload("u", "a.png", bytes.NewReader(pngFile(1)))
		}()
	}
	wg.Wait()

	stored := 0
	for _, err := range errs {
		var dup *DuplicateError
		switch {
		case err == nil:
			stored++
		case !errors.As(err, &dup):
			t.Errorf("unexpected error: %v", err)
		}
	}
	var rows int
	db.QueryRow(`SELECT COUNT(*) FROM media`).Scan(&rows)
	if stored != 1 || rows != 1 || len(files(t, dir, "library")) != 1 {
		t.Errorf("stored = %d, rows = %d, files = %d; want 1 each", stored, rows, len(files(t, dir, "library")))
	}
}

func TestUploadRefusesWhatIsNotMedia(t *testing.T) {
	lib, _, dir := newLibrary(t)
	for name, content := range map[string][]byte{
		"text pretending to be a picture": []byte("<html>not an image</html>"),
		"empty":                           nil,
	} {
		_, err := lib.Upload("u", "photo.jpg", bytes.NewReader(content))
		if !errors.Is(err, ErrUnsupported) {
			t.Errorf("%s: err = %v, want ErrUnsupported", name, err)
		}
	}
	if len(files(t, dir, "library"))+len(files(t, dir, "tmp")) != 0 {
		t.Error("a refused upload left a file behind")
	}
}

func TestUploadRefusesAFileOverTheLimit(t *testing.T) {
	lib, _, dir := newLibrary(t)
	lib.maxUpload.Store(64)
	big := append(pngFile(1), make([]byte, 100)...)

	if _, err := lib.Upload("u", "big.png", bytes.NewReader(big)); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v, want ErrTooLarge", err)
	}
	if _, err := lib.Upload("u", "ok.png", bytes.NewReader(pngFile(2))); err != nil {
		t.Errorf("a file under the limit: %v", err)
	}
	if len(files(t, dir, "library")) != 1 || len(files(t, dir, "tmp")) != 0 {
		t.Error("the refused upload left a file behind")
	}
}

func TestStartupSweepsInterruptedUploads(t *testing.T) {
	_, db, dir := newLibrary(t)
	stray := filepath.Join(dir, "tmp", "upload-123")
	if err := os.WriteFile(stray, []byte("half a file"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := New(db, dir, slog.New(slog.NewTextHandler(io.Discard, nil)), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stray); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the stray temporary file is still there: %v", err)
	}
}

func TestCleanName(t *testing.T) {
	tests := []struct{ in, want string }{
		{"holiday.jpg", "holiday.jpg"},
		{`C:\Users\me\holiday.jpg`, "holiday.jpg"},
		{"../../etc/passwd", "passwd"},
		{"a/b\\c.png", "c.png"},
		{"bad\x00na\nme.png", "badname.png"},
		{"", "unnamed"},
		{"..", "unnamed"},
		{strings.Repeat("é", 300), strings.Repeat("é", 255)},
	}
	for _, tt := range tests {
		if got := cleanName(tt.in); got != tt.want {
			t.Errorf("cleanName(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestExists(t *testing.T) {
	lib, _, _ := newLibrary(t)
	m, err := lib.Upload("u", "a.png", bytes.NewReader(pngFile(1)))
	if err != nil {
		t.Fatal(err)
	}
	unknown := hashOf([]byte("never uploaded"))

	got, err := lib.Exists("u", []string{m.SHA256, unknown})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[m.SHA256] != (Present{ID: m.ID}) {
		t.Errorf("Exists = %v, want only %s", got, m.SHA256)
	}
	if got, _ := lib.Exists("someone else", []string{m.SHA256}); len(got) != 0 {
		t.Errorf("another user sees %v", got)
	}
}
