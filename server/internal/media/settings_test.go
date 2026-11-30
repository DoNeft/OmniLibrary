package media

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"
)

func TestSettingsStartWithTheDefaultsAndSurviveARestart(t *testing.T) {
	lib, db, dir := newLibrary(t)
	got, err := lib.Settings()
	if err != nil || got != (Settings{TrashDays: 30, MaxUploadBytes: 4 << 30}) {
		t.Fatalf("defaults: %+v, %v", got, err)
	}

	want := Settings{TrashDays: 7, MaxUploadBytes: 1 << 20}
	if err := lib.SetSettings(want); err != nil {
		t.Fatal(err)
	}
	again, err := New(db, dir, slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := again.Settings(); got != want {
		t.Errorf("after a restart: %+v, want %+v", got, want)
	}
	if again.MaxUpload() != 1<<20 {
		t.Errorf("MaxUpload = %d after a restart", again.MaxUpload())
	}
}

func TestSettingsRefuseValuesThatMakeNoSense(t *testing.T) {
	lib, _, _ := newLibrary(t)
	for name, s := range map[string]Settings{
		"no retention":           {TrashDays: 0, MaxUploadBytes: 1 << 30},
		"negative":               {TrashDays: -1, MaxUploadBytes: 1 << 30},
		"ten years of bin":       {TrashDays: 3651, MaxUploadBytes: 1 << 30},
		"nothing may enter":      {TrashDays: 30, MaxUploadBytes: 0},
		"a limit that overflows": {TrashDays: 30, MaxUploadBytes: 1<<62 + 1},
		"just over a tebibyte":   {TrashDays: 30, MaxUploadBytes: maxMaxUpload + 1},
	} {
		if err := lib.SetSettings(s); !errors.Is(err, ErrInvalidRequest) {
			t.Errorf("%s: %v, want ErrInvalidRequest", name, err)
		}
	}
	if got, _ := lib.Settings(); got.TrashDays != 30 {
		t.Errorf("a refused change was kept: %+v", got)
	}
}

func TestANewUploadLimitAppliesAtOnce(t *testing.T) {
	lib, _, _ := newLibrary(t)
	if err := lib.SetSettings(Settings{TrashDays: 30, MaxUploadBytes: 64}); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Upload("u", "x", bytes.NewReader(append(pngFile(1), make([]byte, 100)...))); !errors.Is(err, ErrTooLarge) {
		t.Errorf("a file over the new limit: %v, want ErrTooLarge", err)
	}
}

func TestTheScheduledPurgeUsesTheCurrentRetention(t *testing.T) {
	lib, db, _ := newLibrary(t)
	old := time.Now().Add(-10 * 24 * time.Hour).Unix()
	insertRow(t, db, row{id: "old", trashed: true})
	insertRow(t, db, row{id: "fresh", trashed: true})
	mustExec(t, db, `UPDATE media SET deleted_at = ? WHERE id = 'old'`, old)
	mustExec(t, db, `UPDATE media SET deleted_at = ? WHERE id = 'fresh'`, time.Now().Unix())

	if err := lib.SetSettings(Settings{TrashDays: 30, MaxUploadBytes: 1 << 20}); err != nil {
		t.Fatal(err)
	}
	if n, err := lib.PurgeExpired(); err != nil || n != 0 {
		t.Fatalf("with 30 days: purged %d, %v", n, err)
	}
	if err := lib.SetSettings(Settings{TrashDays: 7, MaxUploadBytes: 1 << 20}); err != nil {
		t.Fatal(err)
	}
	if n, err := lib.PurgeExpired(); err != nil || n != 1 {
		t.Fatalf("with 7 days: purged %d, %v", n, err)
	}
	if n := query[int](t, db, `SELECT COUNT(*) FROM media WHERE id = 'fresh'`); n != 1 {
		t.Error("a media trashed a moment ago was purged")
	}
}
