package media

import (
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// newSource returns a source over a fresh folder, with the scan job that adding
// it queued already removed, so that tests count only what they cause.
func newSource(t *testing.T, lib *Library, db *sql.DB) (id, dir string) {
	t.Helper()
	dir = t.TempDir()
	src, err := lib.AddSource("u", "Photos", dir)
	if err != nil {
		t.Fatal(err)
	}
	db.Exec(`DELETE FROM jobs`)
	return src.ID, dir
}

func writeFile(t *testing.T, path string, content []byte, mtime time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, mtime, mtime); err != nil {
		t.Fatal(err)
	}
}

func query[T any](t testing.TB, db *sql.DB, q string, args ...any) T {
	t.Helper()
	var v T
	if err := db.QueryRow(q, args...).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestScanIndexesSupportedFilesInPlace(t *testing.T) {
	lib, db, _ := newLibrary(t)
	src, dir := newSource(t, lib, db)
	mtime := time.Unix(1_700_000_000, 0)
	writeFile(t, filepath.Join(dir, "a.png"), pngFile(1), mtime)
	writeFile(t, filepath.Join(dir, "trips", "b.dat"), pngFile(2), mtime) // the extension means nothing
	writeFile(t, filepath.Join(dir, "notes.txt"), []byte("not media"), mtime)
	writeFile(t, filepath.Join(dir, ".hidden.png"), pngFile(3), mtime)
	writeFile(t, filepath.Join(dir, ".git", "c.png"), pngFile(4), mtime)
	writeFile(t, filepath.Join(dir, "Thumbs.db"), pngFile(5), mtime)

	if err := lib.scan(t.Context(), src); err != nil {
		t.Fatal(err)
	}

	rows, err := db.Query(`SELECT rel_path, original_name, kind, origin, status, size_bytes, file_mtime, sort_date, sha256 IS NULL
		FROM media ORDER BY rel_path`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var rel, name, kind, origin, status string
		var size, fileMtime, sortDate int64
		var unhashed bool
		if err := rows.Scan(&rel, &name, &kind, &origin, &status, &size, &fileMtime, &sortDate, &unhashed); err != nil {
			t.Fatal(err)
		}
		got = append(got, fmt.Sprintf("%s|%s|%s|%s|%s|%d|%d|%d|%v", rel, name, kind, origin, status, size, fileMtime, sortDate, unhashed))
	}
	want := []string{
		fmt.Sprintf("a.png|a.png|image|external|pending|%d|1700000000|1700000000|true", len(pngFile(1))),
		fmt.Sprintf("trips/b.dat|b.dat|image|external|pending|%d|1700000000|1700000000|true", len(pngFile(2))),
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("indexed %q, want %q", got, want)
	}
	if n := query[int](t, db, `SELECT COUNT(*) FROM jobs WHERE type = 'hash'`); n != 2 {
		t.Errorf("%d hash jobs queued, want 2", n)
	}
	if query[sql.NullInt64](t, db, `SELECT last_scan_at FROM sources WHERE id = ?`, src).Int64 == 0 {
		t.Error("last_scan_at not set")
	}
}

func TestRescanOnlyTouchesWhatChanged(t *testing.T) {
	lib, db, _ := newLibrary(t)
	src, dir := newSource(t, lib, db)
	old := time.Unix(1_700_000_000, 0)
	writeFile(t, filepath.Join(dir, "same.png"), pngFile(1), old)
	writeFile(t, filepath.Join(dir, "edited.png"), pngFile(2), old)
	writeFile(t, filepath.Join(dir, "gone.png"), pngFile(3), old)
	if err := lib.scan(t.Context(), src); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"same.png", "edited.png", "gone.png"} { // hash them, as the workers would
		if err := lib.hash(t.Context(), query[string](t, db, `SELECT id FROM media WHERE rel_path = ?`, name)); err != nil {
			t.Fatal(err)
		}
	}
	db.Exec(`DELETE FROM jobs`)

	writeFile(t, filepath.Join(dir, "edited.png"), append(pngFile(2), "more"...), old.Add(time.Hour))
	if err := os.Remove(filepath.Join(dir, "gone.png")); err != nil {
		t.Fatal(err)
	}
	if err := lib.scan(t.Context(), src); err != nil {
		t.Fatal(err)
	}

	status := func(name string) string {
		return query[string](t, db, `SELECT status FROM media WHERE rel_path = ?`, name)
	}
	if got := status("gone.png"); got != "missing" {
		t.Errorf("deleted file status = %q, want missing", got)
	}
	if got := status("same.png"); got != "pending" || query[bool](t, db, `SELECT sha256 IS NULL FROM media WHERE rel_path = 'same.png'`) {
		t.Errorf("unchanged file was reset (status %q)", got)
	}
	if !query[bool](t, db, `SELECT sha256 IS NULL FROM media WHERE rel_path = 'edited.png'`) {
		t.Error("edited file keeps its old hash")
	}
	if n := query[int](t, db, `SELECT COUNT(*) FROM jobs WHERE type = 'hash'`); n != 1 {
		t.Errorf("%d hash jobs queued, want 1 (the edited file)", n)
	}

	writeFile(t, filepath.Join(dir, "gone.png"), pngFile(3), old) // comes back
	if err := lib.scan(t.Context(), src); err != nil {
		t.Fatal(err)
	}
	if got := status("gone.png"); got != "pending" {
		t.Errorf("returned file status = %q, want pending", got)
	}
	if n := query[int](t, db, `SELECT COUNT(*) FROM media`); n != 3 {
		t.Errorf("%d rows, want 3: a rescan must not add rows", n)
	}
}

func TestScanLeavesExcludedFilesAlone(t *testing.T) {
	lib, db, _ := newLibrary(t)
	src, dir := newSource(t, lib, db)
	writeFile(t, filepath.Join(dir, "a.png"), pngFile(1), time.Unix(1_700_000_000, 0))
	if err := lib.scan(t.Context(), src); err != nil {
		t.Fatal(err)
	}
	db.Exec(`UPDATE media SET status = 'excluded'`)
	writeFile(t, filepath.Join(dir, "a.png"), pngFile(9), time.Unix(1_800_000_000, 0))

	if err := lib.scan(t.Context(), src); err != nil {
		t.Fatal(err)
	}
	if got := query[string](t, db, `SELECT status FROM media`); got != "excluded" {
		t.Errorf("status = %q, an excluded file must stay excluded", got)
	}
}

func TestScanSkipsLinksLeavingTheSource(t *testing.T) {
	lib, db, _ := newLibrary(t)
	src, dir := newSource(t, lib, db)
	outside := t.TempDir()
	mtime := time.Unix(1_700_000_000, 0)
	writeFile(t, filepath.Join(outside, "secret.png"), pngFile(7), mtime)
	writeFile(t, filepath.Join(outside, "more", "deep.png"), pngFile(8), mtime)
	writeFile(t, filepath.Join(dir, "real.png"), pngFile(1), mtime)
	symlink(t, filepath.Join(outside, "secret.png"), filepath.Join(dir, "escape.png"))
	symlink(t, filepath.Join(outside, "more"), filepath.Join(dir, "escape-dir"))
	symlink(t, filepath.Join(dir, "real.png"), filepath.Join(dir, "inside.png"))

	if err := lib.scan(t.Context(), src); err != nil {
		t.Fatal(err)
	}
	rows, err := db.Query(`SELECT rel_path FROM media ORDER BY rel_path`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var rel string
		rows.Scan(&rel)
		got = append(got, rel)
	}
	if fmt.Sprint(got) != "[inside.png real.png]" {
		t.Errorf("indexed %v, want a link inside the source followed and the links outside refused", got)
	}
}

func TestHashMarksDuplicatesWithoutDeletingAnything(t *testing.T) {
	lib, db, _ := newLibrary(t)
	src, dir := newSource(t, lib, db)
	mtime := time.Unix(1_700_000_000, 0)
	writeFile(t, filepath.Join(dir, "a.png"), pngFile(1), mtime)
	writeFile(t, filepath.Join(dir, "copy", "a.png"), pngFile(1), mtime)
	if err := lib.scan(t.Context(), src); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"a.png", "copy/a.png"} {
		if err := lib.hash(t.Context(), query[string](t, db, `SELECT id FROM media WHERE rel_path = ?`, rel)); err != nil {
			t.Fatal(err)
		}
	}

	first := query[string](t, db, `SELECT id FROM media WHERE rel_path = 'a.png'`)
	if got := query[sql.NullString](t, db, `SELECT duplicate_of FROM media WHERE rel_path = 'copy/a.png'`); got.String != first {
		t.Errorf("duplicate_of = %q, want %q", got.String, first)
	}
	if got := query[sql.NullString](t, db, `SELECT duplicate_of FROM media WHERE rel_path = 'a.png'`); got.Valid {
		t.Errorf("the first file is flagged as a duplicate of %q", got.String)
	}

	// An upload of the same content now meets the original.
	_, err := lib.Upload("u", "again.png", bytes.NewReader(pngFile(1)))
	var dup *DuplicateError
	if !errors.As(err, &dup) || dup.ID != first {
		t.Errorf("upload error = %v, want a DuplicateError for %s", err, first)
	}
}

func TestHashOfAVanishedFileMarksItMissing(t *testing.T) {
	lib, db, _ := newLibrary(t)
	src, dir := newSource(t, lib, db)
	writeFile(t, filepath.Join(dir, "a.png"), pngFile(1), time.Unix(1_700_000_000, 0))
	if err := lib.scan(t.Context(), src); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "a.png")); err != nil {
		t.Fatal(err)
	}

	id := query[string](t, db, `SELECT id FROM media`)
	if err := lib.hash(t.Context(), id); err != nil {
		t.Fatalf("hash: %v, a vanished file is not a failure to retry", err)
	}
	if got := query[string](t, db, `SELECT status FROM media`); got != "missing" {
		t.Errorf("status = %q, want missing", got)
	}
}

func TestHashErrorsDoNotRevealFolders(t *testing.T) {
	lib, db, _ := newLibrary(t)
	src, dir := newSource(t, lib, db)
	writeFile(t, filepath.Join(dir, "a.png"), pngFile(1), time.Unix(1_700_000_000, 0))
	if err := lib.scan(t.Context(), src); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(dir); err != nil { // the whole source folder disappears
		t.Fatal(err)
	}

	err := lib.hash(t.Context(), query[string](t, db, `SELECT id FROM media`))
	if err == nil {
		t.Fatal("expected an error")
	}
	if bytes.Contains([]byte(err.Error()), []byte(filepath.Base(dir))) {
		t.Errorf("the error shows the folder: %v", err)
	}
}
