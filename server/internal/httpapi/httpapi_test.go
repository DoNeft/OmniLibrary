package httpapi

import (
	"bytes"
	"database/sql"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DoNeft/OmniLibrary/server/internal/auth"
	"github.com/DoNeft/OmniLibrary/server/internal/media"
	"github.com/DoNeft/OmniLibrary/server/internal/store"
)

var testInfo = Info{Name: "OmniLibrary", Version: "test"}

// newTestHandler serves a fresh database: no account yet, setup required.
func newTestHandler(t *testing.T) (http.Handler, *auth.Service) {
	t.Helper()
	return newTestHandlerFor(t, testInfo)
}

func newTestHandlerFor(t *testing.T, info Info) (http.Handler, *auth.Service) {
	t.Helper()
	h, svc, _ := newTestEnv(t, info)
	return h, svc
}

// newTestEnv also returns the database, for tests that must change it directly.
func newTestEnv(t *testing.T, info Info) (http.Handler, *auth.Service, *sql.DB) {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() }) // runs before t.TempDir is removed
	svc, err := auth.New(db)
	if err != nil {
		t.Fatal(err)
	}
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	lib, err := media.New(db, dir, quiet, nil)
	if err != nil {
		t.Fatal(err)
	}
	return NewHandler(info, svc, lib, quiet), svc, db
}

func TestHealthz(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		wantStatus int
		wantBody   string
	}{
		{"get", http.MethodGet, http.StatusOK, `{"status":"ok"}`},
		{"post is refused", http.MethodPost, http.StatusMethodNotAllowed, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h, _ := newTestHandler(t)
			h.ServeHTTP(rec, httptest.NewRequest(tt.method, "/healthz", nil))

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if tt.wantBody != "" && strings.TrimSpace(rec.Body.String()) != tt.wantBody {
				t.Errorf("body = %q, want %q", rec.Body.String(), tt.wantBody)
			}
		})
	}
}

func TestUnknownRouteIsNotFound(t *testing.T) {
	rec := httptest.NewRecorder()
	h, _ := newTestHandler(t)
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/nope", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}

func TestInfo(t *testing.T) {
	rec := httptest.NewRecorder()
	h, _ := newTestHandler(t)
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/info", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("content type = %q", ct)
	}
	want := `{"name":"OmniLibrary","version":"test","setup_required":true}`
	if got := strings.TrimSpace(rec.Body.String()); got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
}

func TestInfoExposesTheCertificateFingerprintWhenThereIsOne(t *testing.T) {
	info := Info{Name: "OmniLibrary", Version: "test", Fingerprint: "AB:CD"}
	rec := httptest.NewRecorder()
	h, _ := newTestHandlerFor(t, info)
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/info", nil))

	want := `{"name":"OmniLibrary","version":"test","cert_fingerprint":"AB:CD","setup_required":true}`
	if got := strings.TrimSpace(rec.Body.String()); got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
}

func TestLoggingRecordsStatusButNeverTheQuery(t *testing.T) {
	var out bytes.Buffer
	log := slog.New(slog.NewTextHandler(&out, nil))
	h, _ := newTestHandler(t)
	handler := Logging(log, h)

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/nope?token=s3cret", nil))

	line := out.String()
	for _, want := range []string{"method=GET", "path=/nope", "status=404"} {
		if !strings.Contains(line, want) {
			t.Errorf("log %q lacks %q", line, want)
		}
	}
	if strings.Contains(line, "s3cret") {
		t.Errorf("log leaks the query string: %q", line)
	}
}
