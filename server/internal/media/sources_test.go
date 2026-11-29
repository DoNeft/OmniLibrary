package media

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAddSourceValidatesThePath(t *testing.T) {
	lib, _, dataDir := newLibrary(t)
	photos := t.TempDir()
	if err := os.WriteFile(filepath.Join(photos, "file.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(photos, "nested"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.AddSource("u", "Photos", photos); err != nil {
		t.Fatalf("a valid folder: %v", err)
	}

	// Built by concatenation: filepath.Join would clean the ".." away. The
	// path leads to an existing folder that overlaps nothing, so only the
	// ".." check can refuse it.
	elsewhere := t.TempDir()
	if err := os.Mkdir(filepath.Join(elsewhere, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	sep := string(filepath.Separator)
	withParentReference := elsewhere + sep + "sub" + sep + ".."

	tests := []struct {
		name string
		path string
	}{
		{"relative path", "photos"},
		{"parent reference", withParentReference},
		{"missing folder", filepath.Join(photos, "nothing")},
		{"a file", filepath.Join(photos, "file.txt")},
		{"the same folder again", photos},
		{"a folder inside an existing source", filepath.Join(photos, "nested")},
		{"the parent of an existing source", filepath.Dir(photos)},
		{"the data folder", dataDir},
		{"a folder inside the data folder", filepath.Join(dataDir, "library")},
		{"the parent of the data folder", filepath.Dir(dataDir)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := lib.AddSource("u", "x", tt.path); !errors.Is(err, ErrInvalidPath) {
				t.Errorf("error = %v, want ErrInvalidPath", err)
			}
		})
	}
}

func TestAddSourceQueuesAScan(t *testing.T) {
	lib, db, _ := newLibrary(t)
	src, err := lib.AddSource("u", "", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var n int
	db.QueryRow(`SELECT COUNT(*) FROM jobs WHERE type = 'scan' AND source_id = ?`, src.ID).Scan(&n)
	if n != 1 {
		t.Errorf("%d scan jobs queued, want 1", n)
	}
	if src.Label == "" {
		t.Error("an empty label should default to the folder name")
	}
}

func TestSourcesBelongToTheirUser(t *testing.T) {
	lib, db, _ := newLibrary(t)
	db.Exec(`INSERT INTO users (id, name, password_hash, created_at) VALUES ('v', 'v', 'x', 0)`)
	src, err := lib.AddSource("u", "Photos", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	if list, _ := lib.Sources("v"); len(list) != 0 {
		t.Errorf("another user lists %v", list)
	}
	if err := lib.DeleteSource("v", src.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("another user deleting: %v, want ErrNotFound", err)
	}
	if err := lib.ScanSource("v", src.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("another user scanning: %v, want ErrNotFound", err)
	}
	if list, _ := lib.Sources("u"); len(list) != 1 || list[0].ID != src.ID {
		t.Errorf("owner lists %v", list)
	}
}

// hashAll hashes every file of the library in the order of their rel_path, so the first one is the original.
func hashAll(t *testing.T, lib *Library, db *sql.DB) {
	t.Helper()
	rows, err := db.Query(`SELECT id FROM media ORDER BY rel_path`)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for rows.Next() {
		var id string
		rows.Scan(&id)
		ids = append(ids, id)
	}
	rows.Close()
	for _, id := range ids {
		if err := lib.hash(t.Context(), id); err != nil {
			t.Fatal(err)
		}
	}
}

// When the original of several duplicates leaves the library, one of them must
// take its place: the unique index allows a single original per content, so
// letting the database null all their duplicate_of at once would fail.
func TestDeleteSourceHandsTheOriginalOverToOneDuplicate(t *testing.T) {
	lib, db, _ := newLibrary(t)
	srcA, dirA := newSource(t, lib, db)
	srcB, dirB := newSource(t, lib, db)
	mtime := time.Unix(1_700_000_000, 0)
	writeFile(t, filepath.Join(dirA, "a.png"), pngFile(1), mtime)
	writeFile(t, filepath.Join(dirB, "one.png"), pngFile(1), mtime)
	writeFile(t, filepath.Join(dirB, "two.png"), pngFile(1), mtime)
	writeFile(t, filepath.Join(dirB, "other.png"), pngFile(2), mtime)
	for _, src := range []string{srcA, srcB} {
		if err := lib.scan(t.Context(), src); err != nil {
			t.Fatal(err)
		}
	}
	hashAll(t, lib, db) // a.png sorts first: it is the original

	if err := lib.DeleteSource("u", srcA); err != nil {
		t.Fatalf("DeleteSource: %v", err)
	}

	if n := query[int](t, db, `SELECT COUNT(*) FROM media`); n != 3 {
		t.Fatalf("%d rows left, want the 3 of source B", n)
	}
	if n := query[int](t, db, `SELECT COUNT(*) FROM media WHERE sha256 = ? AND duplicate_of IS NULL`, hashOf(pngFile(1))); n != 1 {
		t.Errorf("%d originals for the content, want exactly 1", n)
	}
	var original string
	db.QueryRow(`SELECT id FROM media WHERE sha256 = ? AND duplicate_of IS NULL`, hashOf(pngFile(1))).Scan(&original)
	if n := query[int](t, db, `SELECT COUNT(*) FROM media WHERE duplicate_of = ?`, original); n != 1 {
		t.Errorf("%d duplicates point at the new original, want 1", n)
	}
}

func TestDeleteSourceWithSeveralCopiesOfOneFile(t *testing.T) {
	lib, db, _ := newLibrary(t)
	src, dir := newSource(t, lib, db)
	mtime := time.Unix(1_700_000_000, 0)
	for _, rel := range []string{"2020/x.png", "backup/x.png", "copy/x.png"} {
		writeFile(t, filepath.Join(dir, rel), pngFile(1), mtime)
	}
	if err := lib.scan(t.Context(), src); err != nil {
		t.Fatal(err)
	}
	hashAll(t, lib, db)

	if err := lib.DeleteSource("u", src); err != nil {
		t.Fatalf("DeleteSource: %v", err)
	}
	if n := query[int](t, db, `SELECT COUNT(*) FROM media`); n != 0 {
		t.Errorf("%d rows left", n)
	}
}

func TestDeleteSourceForgetsItsMediaButKeepsTheFiles(t *testing.T) {
	lib, db, _ := newLibrary(t)
	photos := t.TempDir()
	file := filepath.Join(photos, "a.png")
	if err := os.WriteFile(file, pngFile(1), 0o600); err != nil {
		t.Fatal(err)
	}
	src, err := lib.AddSource("u", "Photos", photos)
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.scan(t.Context(), src.ID); err != nil {
		t.Fatal(err)
	}

	if err := lib.DeleteSource("u", src.ID); err != nil {
		t.Fatal(err)
	}
	var media, jobs int
	db.QueryRow(`SELECT COUNT(*) FROM media`).Scan(&media)
	db.QueryRow(`SELECT COUNT(*) FROM jobs`).Scan(&jobs)
	if media != 0 || jobs != 0 {
		t.Errorf("%d media and %d jobs left", media, jobs)
	}
	if _, err := os.Stat(file); err != nil {
		t.Errorf("the file in the source folder is gone: %v", err)
	}
}
