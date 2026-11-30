package httpapi

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// configuredEnv is a server whose administrator alice exists and is signed in.
func configuredEnv(t *testing.T) (h http.Handler, token string, db *sql.DB) {
	t.Helper()
	h, svc, db := newTestEnv(t, testInfo)
	if rec := call(t, h, "POST", "/api/v1/setup", "", setupBody(svc.SetupCode())); rec.Code != http.StatusCreated {
		t.Fatalf("setup: %d %s", rec.Code, rec.Body)
	}
	token, _ = login(t, h, "pc")
	return h, token, db
}

func pngFile(n int) []byte {
	return []byte(fmt.Sprintf("\x89PNG\r\n\x1a\nfile number %d", n))
}

func sha(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// upload sends content as the "file" part of a multipart body.
func upload(t *testing.T, h http.Handler, token, filename string, content []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	w.WriteField("note", "ignored")
	part, err := w.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	part.Write(content)
	w.Close()

	req := httptest.NewRequest("POST", "/api/v1/media", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestMediaRoutesNeedASession(t *testing.T) {
	h, _, _ := configuredEnv(t)
	for _, r := range []struct{ method, path string }{
		{"POST", "/api/v1/media"},
		{"GET", "/api/v1/media"},
		{"POST", "/api/v1/media/exists"},
		{"GET", "/api/v1/sources"},
		{"POST", "/api/v1/sources"},
		{"DELETE", "/api/v1/sources/x"},
		{"POST", "/api/v1/sources/x/scan"},
		{"GET", "/api/v1/media/x"},
		{"GET", "/api/v1/media/x/thumb"},
		{"GET", "/api/v1/media/x/preview"},
		{"GET", "/api/v1/media/x/original"},
	} {
		if rec := call(t, h, r.method, r.path, "", ""); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s without a token = %d, want 401", r.method, r.path, rec.Code)
		}
	}
}

func TestUploadAnswersWithTheStoredMedia(t *testing.T) {
	h, token, _ := configuredEnv(t)
	content := pngFile(1)

	rec := upload(t, h, token, `C:\pics\cat.png`, content)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	var got struct {
		ID           string `json:"id"`
		Kind         string `json:"kind"`
		Mime         string `json:"mime"`
		OriginalName string `json:"original_name"`
		SizeBytes    int64  `json:"size_bytes"`
		SHA256       string `json:"sha256"`
		Status       string `json:"status"`
	}
	decode(t, rec, &got)
	if len(got.ID) != 32 || got.Kind != "image" || got.Mime != "image/png" || got.OriginalName != "cat.png" ||
		got.SizeBytes != int64(len(content)) || got.SHA256 != sha(content) || got.Status != "pending" {
		t.Errorf("body = %s", rec.Body)
	}
}

func TestUploadOfADuplicateIs409WithTheExistingID(t *testing.T) {
	h, token, _ := configuredEnv(t)
	var first struct{ ID string }
	decode(t, upload(t, h, token, "a.png", pngFile(1)), &first)

	rec := upload(t, h, token, "b.png", pngFile(1))
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409: %s", rec.Code, rec.Body)
	}
	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
			MediaID string `json:"media_id"`
		}
	}
	decode(t, rec, &body)
	if body.Error.Code != "duplicate" || body.Error.Message == "" || body.Error.MediaID != first.ID {
		t.Errorf("body = %s, want code duplicate and media_id %s", rec.Body, first.ID)
	}
}

func TestUploadRefusals(t *testing.T) {
	h, token, _ := configuredEnv(t)

	if rec := upload(t, h, token, "page.jpg", []byte("<html>not a picture</html>")); rec.Code != http.StatusUnsupportedMediaType || errorCode(t, rec) != "unsupported_type" {
		t.Errorf("text as an image: %d %s", rec.Code, rec.Body)
	}

	req := httptest.NewRequest("POST", "/api/v1/media", strings.NewReader("not multipart"))
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "invalid_request" {
		t.Errorf("not multipart: %d %s", rec.Code, rec.Body)
	}

	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	w.WriteField("note", "no file here")
	w.Close()
	req = httptest.NewRequest("POST", "/api/v1/media", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "invalid_request" {
		t.Errorf("no file part: %d %s", rec.Code, rec.Body)
	}
}

func TestExists(t *testing.T) {
	h, token, _ := configuredEnv(t)
	var stored struct{ ID string }
	decode(t, upload(t, h, token, "a.png", pngFile(1)), &stored)
	unknown := sha([]byte("never uploaded"))

	rec := call(t, h, "POST", "/api/v1/media/exists", token, `{"hashes":["`+sha(pngFile(1))+`","`+unknown+`"]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	var out struct {
		Items []struct {
			SHA256  string `json:"sha256"`
			MediaID string `json:"media_id"`
		}
	}
	decode(t, rec, &out)
	if len(out.Items) != 1 || out.Items[0].SHA256 != sha(pngFile(1)) || out.Items[0].MediaID != stored.ID {
		t.Errorf("body = %s", rec.Body)
	}

	rec = call(t, h, "POST", "/api/v1/media/exists", token, `{"hashes":[]}`)
	if !strings.Contains(rec.Body.String(), `"items":[]`) {
		t.Errorf("nothing found should be [] and not null: %s", rec.Body)
	}
}

func TestExistsValidatesTheBatch(t *testing.T) {
	h, token, _ := configuredEnv(t)
	hash := sha([]byte("x"))
	many := `"` + strings.Join(strings.Fields(strings.Repeat(hash+" ", 1001)), `","`) + `"`
	exactly := `"` + strings.Join(strings.Fields(strings.Repeat(hash+" ", 1000)), `","`) + `"`

	tests := []struct {
		name string
		body string
		want int
	}{
		{"exactly 1000", `{"hashes":[` + exactly + `]}`, http.StatusOK},
		{"1001", `{"hashes":[` + many + `]}`, http.StatusBadRequest},
		{"not hex", `{"hashes":["` + strings.Repeat("z", 64) + `"]}`, http.StatusBadRequest},
		{"too short", `{"hashes":["abc"]}`, http.StatusBadRequest},
		{"upper case is normalised", `{"hashes":["` + strings.ToUpper(hash) + `"]}`, http.StatusOK},
		{"missing field", `{}`, http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if rec := call(t, h, "POST", "/api/v1/media/exists", token, tt.body); rec.Code != tt.want {
				t.Errorf("status = %d, want %d: %.200s", rec.Code, tt.want, rec.Body)
			}
		})
	}
}

func TestSourcesLifecycle(t *testing.T) {
	h, token, _ := configuredEnv(t)
	dir := t.TempDir()

	rec := call(t, h, "POST", "/api/v1/sources", token, fmt.Sprintf(`{"label":"Photos","path":%q}`, dir))
	if rec.Code != http.StatusCreated {
		t.Fatalf("add: %d %s", rec.Code, rec.Body)
	}
	var src struct {
		ID              string  `json:"id"`
		Label           string  `json:"label"`
		LastScanAt      *string `json:"last_scan_at"`
		AllowDiskDelete bool    `json:"allow_disk_delete"`
	}
	decode(t, rec, &src)
	if src.ID == "" || src.Label != "Photos" || src.LastScanAt != nil || src.AllowDiskDelete {
		t.Errorf("source = %s", rec.Body)
	}

	rec = call(t, h, "GET", "/api/v1/sources", token, "")
	var list struct {
		Items []struct{ ID string }
	}
	decode(t, rec, &list)
	if rec.Code != http.StatusOK || len(list.Items) != 1 || list.Items[0].ID != src.ID {
		t.Errorf("list: %d %s", rec.Code, rec.Body)
	}

	rec = call(t, h, "PATCH", "/api/v1/sources/"+src.ID, token, `{"allow_disk_delete":true}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"allow_disk_delete":true`) {
		t.Errorf("allow deleting: %d %s", rec.Code, rec.Body)
	}
	if rec := call(t, h, "PATCH", "/api/v1/sources/"+src.ID, token, `{}`); rec.Code != http.StatusBadRequest {
		t.Errorf("a patch with nothing to change: %d, want 400", rec.Code)
	}
	if rec := call(t, h, "PATCH", "/api/v1/sources/nothing", token, `{"allow_disk_delete":true}`); rec.Code != http.StatusNotFound {
		t.Errorf("patch of an unknown source: %d, want 404", rec.Code)
	}
	if rec := call(t, h, "POST", "/api/v1/sources/"+src.ID+"/scan", token, ""); rec.Code != http.StatusAccepted {
		t.Errorf("scan: %d %s", rec.Code, rec.Body)
	}
	if rec := call(t, h, "POST", "/api/v1/sources/nothing/scan", token, ""); rec.Code != http.StatusNotFound {
		t.Errorf("scan of an unknown source: %d", rec.Code)
	}
	if rec := call(t, h, "DELETE", "/api/v1/sources/"+src.ID, token, ""); rec.Code != http.StatusNoContent {
		t.Errorf("delete: %d %s", rec.Code, rec.Body)
	}
	if rec := call(t, h, "DELETE", "/api/v1/sources/"+src.ID, token, ""); rec.Code != http.StatusNotFound {
		t.Errorf("second delete: %d", rec.Code)
	}
}

func TestAddSourceRefusesBadPaths(t *testing.T) {
	h, token, _ := configuredEnv(t)
	// An existing folder reached through "..", so that only that check can refuse it.
	elsewhere := t.TempDir()
	if err := os.Mkdir(filepath.Join(elsewhere, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	sep := string(filepath.Separator)
	for name, path := range map[string]string{
		"relative":         "photos",
		"parent reference": elsewhere + sep + "sub" + sep + "..",
		"missing":          elsewhere + sep + "nothing",
	} {
		rec := call(t, h, "POST", "/api/v1/sources", token, fmt.Sprintf(`{"path":%q}`, path))
		if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "invalid_path" {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
}

func TestSourcesAreForAdministrators(t *testing.T) {
	h, token, db := configuredEnv(t)
	if _, err := db.Exec(`UPDATE users SET is_admin = 0`); err != nil {
		t.Fatal(err)
	}
	for _, r := range []struct{ method, path, body string }{
		{"GET", "/api/v1/sources", ""},
		{"POST", "/api/v1/sources", fmt.Sprintf(`{"path":%q}`, t.TempDir())},
		{"PATCH", "/api/v1/sources/x", `{"allow_disk_delete":true}`},
		{"DELETE", "/api/v1/sources/x", ""},
		{"POST", "/api/v1/sources/x/scan", ""},
	} {
		rec := call(t, h, r.method, r.path, token, r.body)
		if rec.Code != http.StatusForbidden || errorCode(t, rec) != "forbidden" {
			t.Errorf("%s %s: %d %s, want 403", r.method, r.path, rec.Code, rec.Body)
		}
	}
	if rec := upload(t, h, token, "a.png", pngFile(1)); rec.Code != http.StatusCreated {
		t.Errorf("a plain user can still upload: %d %s", rec.Code, rec.Body)
	}
}
