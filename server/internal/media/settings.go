package media

import (
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"time"
)

const (
	defaultTrashDays = 30
	maxTrashDays     = 3650
	// A limit near the largest int64 would overflow the arithmetic of the upload.
	maxMaxUpload = 1 << 40 // 1 TiB
)

// Settings are what the administrator may change, stored in the settings table.
type Settings struct {
	TrashDays      int   `json:"trash_days"`       // how long the trash keeps media before the purge
	MaxUploadBytes int64 `json:"max_upload_bytes"` // the largest file Upload accepts
}

// Settings returns the current settings, with the defaults for what was never set.
func (l *Library) Settings() (Settings, error) {
	s := Settings{TrashDays: defaultTrashDays, MaxUploadBytes: defaultMaxUpload}
	for key, dest := range map[string]any{"trash_days": &s.TrashDays, "max_upload_bytes": &s.MaxUploadBytes} {
		var value string
		err := l.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&value)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return Settings{}, fmt.Errorf("read setting %s: %w", key, err)
		}
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return Settings{}, fmt.Errorf("read setting %s: %w", key, err)
		}
		switch d := dest.(type) {
		case *int:
			*d = int(n)
		case *int64:
			*d = n
		}
	}
	return s, nil
}

// SetSettings validates and stores the settings, and applies the upload limit
// to the uploads that start from now on.
func (l *Library) SetSettings(s Settings) error {
	if s.TrashDays < 1 || s.TrashDays > maxTrashDays {
		return invalid("trash_days must be between 1 and %d", maxTrashDays)
	}
	if s.MaxUploadBytes < 1 || s.MaxUploadBytes > maxMaxUpload {
		return invalid("max_upload_bytes must be between 1 and %d", int64(maxMaxUpload))
	}
	tx, err := l.db.Begin()
	if err != nil {
		return fmt.Errorf("save settings: %w", err)
	}
	defer tx.Rollback()
	for key, value := range map[string]int64{"trash_days": int64(s.TrashDays), "max_upload_bytes": s.MaxUploadBytes} {
		_, err := tx.Exec(`INSERT INTO settings (key, value) VALUES (?, ?)
			ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, strconv.FormatInt(value, 10))
		if err != nil {
			return fmt.Errorf("save settings: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("save settings: %w", err)
	}
	l.maxUpload.Store(s.MaxUploadBytes)
	return nil
}

// PurgeExpired purges, for every user, the media that have been in the trash
// for longer than the retention setting.
func (l *Library) PurgeExpired() (int, error) {
	s, err := l.Settings()
	if err != nil {
		return 0, err
	}
	return l.purgeTrash(time.Now().AddDate(0, 0, -s.TrashDays), "")
}
