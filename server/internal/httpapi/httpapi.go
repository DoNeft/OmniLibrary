// Package httpapi exposes the server over HTTP.
package httpapi

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/DoNeft/OmniLibrary/server/internal/auth"
	"github.com/DoNeft/OmniLibrary/server/internal/media"
)

// Info is the public description of the server, served by GET /api/v1/info.
type Info struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	// Fingerprint of the public key of the self-signed certificate, which the
	// app asks the user to confirm and then pins. Empty with a public
	// certificate: the system's own validation applies there.
	Fingerprint string `json:"cert_fingerprint,omitempty"`
}

type api struct {
	auth *auth.Service
	lib  *media.Library
	log  *slog.Logger
}

// NewHandler returns the root handler of the server.
//
// Access is denied by default: a route is public only if it is registered
// below without private(), and every unknown /api/v1/ path goes through
// private() too, so a route added later is closed until someone opens it.
func NewHandler(info Info, svc *auth.Service, lib *media.Library, log *slog.Logger) http.Handler {
	a := &api{auth: svc, lib: lib, log: log}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", healthz)
	mux.HandleFunc("GET /api/v1/info", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, struct {
			Info
			SetupRequired bool `json:"setup_required"`
		}{info, svc.SetupRequired()})
	})
	mux.HandleFunc("POST /api/v1/setup", a.setup)
	mux.HandleFunc("POST /api/v1/auth/login", a.login)

	mux.Handle("POST /api/v1/auth/logout", a.private(a.logout))
	mux.Handle("GET /api/v1/auth/sessions", a.private(a.listSessions))
	mux.Handle("DELETE /api/v1/auth/sessions/{id}", a.private(a.revokeSession))
	mux.Handle("GET /api/v1/media", a.private(a.listMedia))
	mux.Handle("POST /api/v1/media", a.private(a.upload))
	mux.Handle("POST /api/v1/media/exists", a.private(a.exists))
	mux.Handle("POST /api/v1/media/batch", a.private(a.batch))
	mux.Handle("GET /api/v1/media/random", a.private(a.randomMedia))
	mux.Handle("GET /api/v1/media/{id}", a.private(a.getMedia))
	mux.Handle("PATCH /api/v1/media/{id}", a.private(a.patchMedia))
	mux.Handle("DELETE /api/v1/media/{id}", a.private(a.trashMedia))
	mux.Handle("POST /api/v1/media/{id}/restore", a.private(a.restoreMedia))
	mux.Handle("DELETE /api/v1/trash", a.private(a.emptyTrash))
	mux.Handle("GET /api/v1/media/{id}/thumb", a.private(a.preview("thumb")))
	mux.Handle("GET /api/v1/media/{id}/preview", a.private(a.preview("preview")))
	mux.Handle("GET /api/v1/media/{id}/original", a.private(a.original))
	mux.Handle("GET /api/v1/tags", a.private(a.listTags))
	mux.Handle("POST /api/v1/tags", a.private(a.createTag))
	mux.Handle("PATCH /api/v1/tags/{id}", a.private(a.patchTag))
	mux.Handle("DELETE /api/v1/tags/{id}", a.private(a.deleteTag))
	mux.Handle("GET /api/v1/albums", a.private(a.listAlbums))
	mux.Handle("POST /api/v1/albums", a.private(a.createAlbum))
	mux.Handle("PATCH /api/v1/albums/{id}", a.private(a.patchAlbum))
	mux.Handle("DELETE /api/v1/albums/{id}", a.private(a.deleteAlbum))
	mux.Handle("POST /api/v1/albums/{id}/media", a.private(a.addToAlbum))
	mux.Handle("DELETE /api/v1/albums/{id}/media", a.private(a.removeFromAlbum))
	mux.Handle("GET /api/v1/settings", a.admin(a.getSettings))
	mux.Handle("PUT /api/v1/settings", a.admin(a.putSettings))
	mux.Handle("GET /api/v1/sources", a.admin(a.listSources))
	mux.Handle("POST /api/v1/sources", a.admin(a.addSource))
	mux.Handle("PATCH /api/v1/sources/{id}", a.admin(a.patchSource))
	mux.Handle("DELETE /api/v1/sources/{id}", a.admin(a.deleteSource))
	mux.Handle("POST /api/v1/sources/{id}/scan", a.admin(a.scanSource))
	mux.Handle("/api/v1/", a.private(func(w http.ResponseWriter, r *http.Request, _ auth.Session) {
		writeProblem(w, http.StatusNotFound, "not_found", "Not found.")
	}))
	return noSniff(mux)
}

func healthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}

// noSniff stops browsers from guessing another type than the one we declare.
func noSniff(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
