package media

import (
	"errors"
	"testing"
)

func TestAllowDiskDeleteIsSetPerSourceAndPerUser(t *testing.T) {
	lib, db, _ := newLibrary(t)
	mustExec(t, db, `INSERT INTO users (id, name, password_hash, created_at) VALUES ('v', 'v', 'x', 0)`)
	src, _ := newSource(t, lib, db)

	got, err := lib.SetAllowDiskDelete("u", src, true)
	if err != nil || !got.AllowDiskDelete {
		t.Fatalf("allow: %+v, %v", got, err)
	}
	if got, _ := lib.SetAllowDiskDelete("u", src, false); got.AllowDiskDelete {
		t.Error("the option stayed on")
	}
	if _, err := lib.SetAllowDiskDelete("v", src, true); !errors.Is(err, ErrNotFound) {
		t.Errorf("another user's source: %v, want ErrNotFound", err)
	}
	if on := query[bool](t, db, `SELECT allow_disk_delete FROM sources WHERE id = ?`, src); on {
		t.Error("another user turned the option on")
	}
}
