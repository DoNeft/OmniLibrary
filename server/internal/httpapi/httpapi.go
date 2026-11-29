// Package httpapi exposes the server over HTTP.
package httpapi

import (
	"encoding/json"
	"net/http"
)

// Info is the public description of the server, served by GET /api/v1/info.
type Info struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// NewHandler returns the root handler of the server.
func NewHandler(info Info) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthz)
	mux.HandleFunc("GET /api/v1/info", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(info)
	})
	return mux
}

func healthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}
