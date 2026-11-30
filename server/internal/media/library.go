package media

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/DoNeft/OmniLibrary/server/internal/jobs"
)

const (
	defaultMaxUpload = 4 << 30 // 4 GiB, see the design document (section 9)
	maxNameRunes     = 255
)

var (
	ErrUnsupported = errors.New("unsupported file type")
	ErrTooLarge    = errors.New("file too large")
)

// DuplicateError reports that the library already holds the same content.
// Restored is set when the original was in the trash and has just been taken
// out: whoever sends a file again wants it, so the upload brings it back.
type DuplicateError struct {
	ID       string
	Restored bool
}

func (e *DuplicateError) Error() string { return "already in the library as " + e.ID }

// Library stores media: files sent by the app go under <data>/library,
// external folders are indexed in place.
type Library struct {
	db        *sql.DB
	log       *slog.Logger
	dataDir   string
	maxUpload atomic.Int64 // read by every upload, changed by SetSettings
	thumbs    Thumbnailer  // nil without ffmpeg
}

// Media is what the app is told about a stored file.
type Media struct {
	ID           string
	Kind         string
	Mime         string
	OriginalName string
	SizeBytes    int64
	SHA256       string
	Status       string
	Favorite     bool
	DuplicateOf  string // the id of the original, for a copy
	// Known once the media has been probed; zero before.
	Width, Height int
	DurationMS    int64
	SortDate      time.Time
	// ThumbVersion is when the previews were made (Unix seconds), zero while
	// there are none. The app puts it in their URL, so that a new version is
	// fetched and the old one can be cached for ever.
	ThumbVersion int64
}

// New prepares the folders of the library. Temporary files left by an
// interrupted upload are removed: nothing else is writing to them. Without a
// thumbnailer, media wait for their previews until the server runs with one.
func New(db *sql.DB, dataDir string, log *slog.Logger, t Thumbnailer) (*Library, error) {
	tmp := filepath.Join(dataDir, "tmp")
	if err := os.RemoveAll(tmp); err != nil {
		return nil, fmt.Errorf("clean temporary files: %w", err)
	}
	for _, d := range []string{tmp, filepath.Join(dataDir, "library")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return nil, fmt.Errorf("create %s folder: %w", filepath.Base(d), err)
		}
	}
	l := &Library{db: db, log: log, dataDir: dataDir, thumbs: t}
	s, err := l.Settings()
	if err != nil {
		return nil, err
	}
	l.maxUpload.Store(s.MaxUploadBytes)
	return l, nil
}

// MaxUpload is the largest file Upload accepts, in bytes.
func (l *Library) MaxUpload() int64 { return l.maxUpload.Load() }

// Upload reads r once: the type is sniffed from the first bytes, the SHA-256
// is computed while the file is written to a temporary file, and the file
// goes into the library only if no one has stored the same content before.
//
// The order matters for a crash: the file is moved into place first and the
// row inserted after, so a crash leaves at worst an unreferenced file, never
// a row without its file.
func (l *Library) Upload(userID, name string, r io.Reader) (Media, error) {
	limited := &io.LimitedReader{R: r, N: l.MaxUpload() + 1}
	head := make([]byte, HeadSize)
	n, err := io.ReadFull(limited, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return Media{}, fmt.Errorf("read upload: %w", err)
	}
	head = head[:n]
	typ, ok := Sniff(head)
	if !ok {
		return Media{}, ErrUnsupported
	}

	tmp, err := os.CreateTemp(filepath.Join(l.dataDir, "tmp"), "upload-*")
	if err != nil {
		return Media{}, fmt.Errorf("create temporary file: %w", err)
	}
	defer os.Remove(tmp.Name()) // fails harmlessly once the file has been moved

	sum := sha256.New()
	size, err := io.Copy(io.MultiWriter(tmp, sum), io.MultiReader(bytes.NewReader(head), limited))
	if err != nil {
		tmp.Close()
		return Media{}, fmt.Errorf("write upload: %w", err)
	}
	if limited.N <= 0 {
		tmp.Close()
		return Media{}, ErrTooLarge
	}
	if err := tmp.Sync(); err != nil { // the data must be on disk before the row says it is
		tmp.Close()
		return Media{}, fmt.Errorf("flush upload: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return Media{}, fmt.Errorf("close upload: %w", err)
	}

	id, err := newID()
	if err != nil {
		return Media{}, err
	}
	rel := id[:2] + "/" + id[2:4] + "/" + id + typ.Ext
	final := filepath.Join(l.dataDir, "library", filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(final), 0o700); err != nil {
		return Media{}, fmt.Errorf("create library folder: %w", err)
	}
	if err := os.Rename(tmp.Name(), final); err != nil {
		return Media{}, fmt.Errorf("store file: %w", err)
	}

	m := Media{ID: id, Kind: typ.Kind, Mime: typ.Mime, OriginalName: cleanName(name),
		SizeBytes: size, SHA256: hex.EncodeToString(sum.Sum(nil)), Status: "pending"}
	if err := l.insertUpload(userID, rel, m); err != nil {
		os.Remove(final)
		return Media{}, err
	}
	return m, nil
}

// insertUpload inserts the row of an uploaded file and queues its probe in the same
// transaction, or returns a DuplicateError if the content is already stored.
func (l *Library) insertUpload(userID, rel string, m Media) error {
	tx, err := l.db.Begin()
	if err != nil {
		return fmt.Errorf("record media: %w", err)
	}
	defer tx.Rollback()
	now := time.Now().Unix()
	// One statement, so two simultaneous uploads of the same content cannot
	// both pass the check.
	res, err := tx.Exec(`INSERT INTO media (id, user_id, kind, mime, origin, rel_path, original_name, size_bytes, sha256, sort_date, added_at)
		SELECT ?, ?, ?, ?, 'managed', ?, ?, ?, ?, ?, ?
		WHERE NOT EXISTS (SELECT 1 FROM media WHERE user_id = ? AND sha256 = ? AND duplicate_of IS NULL)`,
		m.ID, userID, m.Kind, m.Mime, rel, m.OriginalName, m.SizeBytes, m.SHA256, now, now, userID, m.SHA256)
	if err != nil {
		return fmt.Errorf("record media: %w", err)
	}
	if added, _ := res.RowsAffected(); added == 0 {
		var existing string
		err := tx.QueryRow(`SELECT id FROM media WHERE user_id = ? AND sha256 = ? AND duplicate_of IS NULL`,
			userID, m.SHA256).Scan(&existing)
		if err != nil {
			return fmt.Errorf("find the duplicate: %w", err)
		}
		res, err := tx.Exec(`UPDATE media SET deleted_at = NULL WHERE id = ? AND deleted_at IS NOT NULL`, existing)
		if err != nil {
			return fmt.Errorf("restore the duplicate: %w", err)
		}
		restored, _ := res.RowsAffected()
		if err := tx.Commit(); err != nil { // the restoration is a result, not a failure
			return fmt.Errorf("restore the duplicate: %w", err)
		}
		return &DuplicateError{ID: existing, Restored: restored > 0}
	}
	if err := jobs.Enqueue(tx, "probe", m.ID, ""); err != nil {
		return err
	}
	return tx.Commit()
}

// Present is a media the library holds. InTrash tells the import that the
// content is there but deleted: the app restores it instead of sending it again.
type Present struct {
	ID      string
	InTrash bool
}

// Exists tells which of the hashes the library already holds, with the media:
// the import uses it to send only what is new.
func (l *Library) Exists(userID string, hashes []string) (map[string]Present, error) {
	found := map[string]Present{}
	if len(hashes) == 0 {
		return found, nil
	}
	args := []any{userID}
	for _, h := range hashes {
		args = append(args, h)
	}
	rows, err := l.db.Query(`SELECT sha256, id, deleted_at IS NOT NULL FROM media
		WHERE user_id = ? AND duplicate_of IS NULL AND sha256 IN (`+placeholders(len(hashes))+`)`, args...)
	if err != nil {
		return nil, fmt.Errorf("look up hashes: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var hash string
		var p Present
		if err := rows.Scan(&hash, &p.ID, &p.InTrash); err != nil {
			return nil, fmt.Errorf("read hash: %w", err)
		}
		found[hash] = p
	}
	return found, rows.Err()
}

// cleanName keeps the base name of what the client sent, whichever kind of
// separator it used (a backslash is no separator on Linux, but the client may
// be on Windows). The name is only a label kept in the database.
func cleanName(name string) string {
	name = strings.ReplaceAll(name, `\`, "/")
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name)
	if runes := []rune(name); len(runes) > maxNameRunes {
		name = string(runes[:maxNameRunes])
	}
	if name = strings.TrimSpace(name); name == "" || name == "." || name == ".." {
		return "unnamed"
	}
	return name
}

// newID returns a random 128-bit identifier in hexadecimal.
func newID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("random id: %w", err)
	}
	return hex.EncodeToString(b), nil
}
