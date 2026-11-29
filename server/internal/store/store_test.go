package store

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

// openTest registers the close after t.TempDir, so it runs first: Windows
// cannot remove a folder holding an open database.
func openTest(t *testing.T, dir string) *sql.DB {
	t.Helper()
	db, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func pragma(t *testing.T, c *sql.Conn, name string) string {
	t.Helper()
	var v string
	if err := c.QueryRowContext(t.Context(), "PRAGMA "+name).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestOpenCreatesDatabaseOnFirstRun(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	db := openTest(t, dir)

	if _, err := os.Stat(filepath.Join(dir, "omnilibrary.db")); err != nil {
		t.Fatalf("database file: %v", err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM settings`).Scan(&n); err != nil {
		t.Fatalf("settings table: %v", err)
	}
}

func TestPragmasApplyToEveryConnection(t *testing.T) {
	db := openTest(t, t.TempDir())

	// Holding the first connection forces the pool to open a second one.
	for i := 0; i < 2; i++ {
		c, err := db.Conn(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		if got := pragma(t, c, "journal_mode"); got != "wal" {
			t.Errorf("conn %d: journal_mode = %q, want wal", i, got)
		}
		if got := pragma(t, c, "foreign_keys"); got != "1" {
			t.Errorf("conn %d: foreign_keys = %q, want 1", i, got)
		}
	}
}

func TestReopenReplaysMigrationsWithoutError(t *testing.T) {
	dir := t.TempDir()
	first := openTest(t, dir)
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	second := openTest(t, dir)
	files, err := migrationFiles.ReadDir("migrations")
	if err != nil {
		t.Fatal(err)
	}
	var n int
	if err := second.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != len(files) {
		t.Errorf("recorded migrations = %d, want %d (one per file)", n, len(files))
	}
}

func TestFailedMigrationLeavesNoTrace(t *testing.T) {
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(t.TempDir(), "t.db")))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	files := fstest.MapFS{
		"0001_a.sql": {Data: []byte(`CREATE TABLE a (x);`)},
		"0002_b.sql": {Data: []byte(`CREATE TABLE b (x); INSERT INTO missing VALUES (1);`)},
	}
	if err := migrate(db, files); err == nil {
		t.Fatal("expected the broken migration to fail")
	}

	var tables, recorded int
	db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name = 'b'`).Scan(&tables)
	db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&recorded)
	if tables != 0 {
		t.Error("table b survived the failed migration")
	}
	if recorded != 1 {
		t.Errorf("recorded migrations = %d, want 1 (only 0001)", recorded)
	}
}
