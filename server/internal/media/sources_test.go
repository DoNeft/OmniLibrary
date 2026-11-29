package media

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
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

	tests := []struct {
		name string
		path string
	}{
		{"relative path", "photos"},
		{"parent reference", filepath.Join(photos, "nested", "..", "nested")},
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
