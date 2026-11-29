package httpapi

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// get sends a GET with the given extra headers, as name, value pairs.
func get(t *testing.T, h http.Handler, path, token string, headers ...string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest("GET", path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	for i := 0; i < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// dataDir is the folder of the test database, where the server keeps its files.
func dataDir(t *testing.T, db *sql.DB) string {
	t.Helper()
	var seq int
	var name, file string
	if err := db.QueryRow(`PRAGMA database_list`).Scan(&seq, &name, &file); err != nil {
		t.Fatal(err)
	}
	return filepath.Dir(file)
}

func uploadID(t *testing.T, h http.Handler, token string, content []byte) string {
	t.Helper()
	rec := upload(t, h, token, "a.png", content)
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body)
	}
	var m struct{ ID string }
	decode(t, rec, &m)
	return m.ID
}

func TestGetMediaDescribesIt(t *testing.T) {
	h, token, db := configuredEnv(t)
	id := uploadID(t, h, token, pngFile(1))
	if _, err := db.Exec(`UPDATE media SET width = 800, height = 600, sort_date = 1700000000 WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}

	rec := get(t, h, "/api/v1/media/"+id, token)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	var got struct {
		ID           string  `json:"id"`
		Width        *int    `json:"width"`
		Height       *int    `json:"height"`
		DurationMS   *int64  `json:"duration_ms"`
		Date         *string `json:"date"`
		ThumbVersion *int64  `json:"thumb_version"`
	}
	decode(t, rec, &got)
	if got.ID != id || got.Width == nil || *got.Width != 800 || *got.Height != 600 ||
		got.Date == nil || *got.Date != "2023-11-14T22:13:20Z" || got.DurationMS != nil || got.ThumbVersion != nil {
		t.Errorf("body = %s", rec.Body)
	}

	if rec := get(t, h, "/api/v1/media/"+"0123456789abcdef0123456789abcdef", token); rec.Code != http.StatusNotFound {
		t.Errorf("unknown media = %d, want 404", rec.Code)
	}
}

func TestPreviewsAreServedOnceReadyWithAnETag(t *testing.T) {
	h, token, db := configuredEnv(t)
	id := uploadID(t, h, token, pngFile(1))

	rec := get(t, h, "/api/v1/media/"+id+"/thumb", token)
	if rec.Code != http.StatusNotFound || errorCode(t, rec) != "not_ready" {
		t.Errorf("before the previews exist: %d %s", rec.Code, rec.Body)
	}
	db.Exec(`UPDATE media SET status = 'failed' WHERE id = ?`, id)
	if rec := get(t, h, "/api/v1/media/"+id+"/thumb", token); errorCode(t, rec) != "no_preview" {
		t.Errorf("when they could not be made: %d %s", rec.Code, rec.Body)
	}

	cache := filepath.Join(dataDir(t, db), "cache", id)
	if err := os.MkdirAll(cache, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cache, "thumb.webp"), []byte("RIFF-thumb"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cache, "preview.webp"), []byte("RIFF-preview"), 0o600); err != nil {
		t.Fatal(err)
	}
	db.Exec(`UPDATE media SET status = 'ready', thumbs_at = 1700000000 WHERE id = ?`, id)

	for variant, want := range map[string]string{"thumb": "RIFF-thumb", "preview": "RIFF-preview"} {
		rec := get(t, h, "/api/v1/media/"+id+"/"+variant, token)
		if rec.Code != http.StatusOK || rec.Body.String() != want {
			t.Fatalf("%s: %d %q", variant, rec.Code, rec.Body)
		}
		header := rec.Header()
		if header.Get("Content-Type") != "image/webp" || header.Get("ETag") != `"1700000000"` ||
			header.Get("Cache-Control") != "private, max-age=31536000, immutable" ||
			header.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s headers = %v", variant, header)
		}
		if again := get(t, h, "/api/v1/media/"+id+"/"+variant, token, "If-None-Match", `"1700000000"`); again.Code != http.StatusNotModified {
			t.Errorf("%s with the same ETag = %d, want 304", variant, again.Code)
		}
	}
}

func TestOriginalSupportsRangeAndKeepsTheDetectedType(t *testing.T) {
	h, token, _ := configuredEnv(t)
	content := append(pngFile(1), []byte(" and some more bytes")...)
	id := uploadID(t, h, token, content)

	rec := get(t, h, "/api/v1/media/"+id+"/original", token)
	if rec.Code != http.StatusOK || rec.Body.String() != string(content) {
		t.Fatalf("whole file: %d", rec.Code)
	}
	if rec.Header().Get("Content-Type") != "image/png" || rec.Header().Get("Accept-Ranges") != "bytes" ||
		rec.Header().Get("Cache-Control") != "private, no-cache" {
		t.Errorf("headers = %v", rec.Header())
	}

	part := get(t, h, "/api/v1/media/"+id+"/original", token, "Range", "bytes=2-5")
	if part.Code != http.StatusPartialContent || part.Body.String() != string(content[2:6]) ||
		part.Header().Get("Content-Range") != "bytes 2-5/"+strconv.Itoa(len(content)) {
		t.Errorf("range: %d %q %v", part.Code, part.Body, part.Header())
	}

	etag := rec.Header().Get("ETag")
	if again := get(t, h, "/api/v1/media/"+id+"/original", token, "If-None-Match", etag); again.Code != http.StatusNotModified {
		t.Errorf("same ETag = %d, want 304", again.Code)
	}
}

func TestOriginalOfAVanishedFileIsNotFound(t *testing.T) {
	h, token, db := configuredEnv(t)
	id := uploadID(t, h, token, pngFile(1))
	var rel string
	if err := db.QueryRow(`SELECT rel_path FROM media WHERE id = ?`, id).Scan(&rel); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dataDir(t, db), "library", filepath.FromSlash(rel))); err != nil {
		t.Fatal(err)
	}
	if rec := get(t, h, "/api/v1/media/"+id+"/original", token); rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}
