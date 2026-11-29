package auth

import (
	"database/sql"
	"testing"
	"time"

	"github.com/DoNeft/OmniLibrary/server/internal/store"
)

const goodPassword = "correct horse battery"

// newTestService opens a fresh database. The close is registered after
// t.TempDir, so it runs first: Windows cannot remove an open database.
func newTestService(t *testing.T) (*Service, *sql.DB) {
	t.Helper()
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	svc, err := New(db)
	if err != nil {
		t.Fatal(err)
	}
	return svc, db
}

// newTestServiceWithUser is a service whose administrator "alice" exists, with
// a clock the test can move.
func newTestServiceWithUser(t *testing.T) (*Service, *sql.DB, *time.Time) {
	t.Helper()
	svc, db := newTestService(t)
	if err := svc.Setup("1.2.3.4", svc.SetupCode(), "alice", goodPassword); err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return clock }
	return svc, db, &clock
}
