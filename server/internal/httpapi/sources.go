package httpapi

import (
	"net/http"
	"time"

	"github.com/DoNeft/OmniLibrary/server/internal/auth"
	"github.com/DoNeft/OmniLibrary/server/internal/media"
)

type sourceView struct {
	ID              string     `json:"id"`
	Label           string     `json:"label"`
	Path            string     `json:"path"`
	LastScanAt      *time.Time `json:"last_scan_at"`
	AllowDiskDelete bool       `json:"allow_disk_delete"`
}

func newSourceView(s media.Source) sourceView {
	v := sourceView{ID: s.ID, Label: s.Label, Path: s.Path, AllowDiskDelete: s.AllowDiskDelete}
	if !s.LastScanAt.IsZero() {
		t := s.LastScanAt.UTC()
		v.LastScanAt = &t
	}
	return v
}

func (a *api) listSources(w http.ResponseWriter, _ *http.Request, sess auth.Session) {
	list, err := a.lib.Sources(sess.UserID)
	if err != nil {
		a.writeMediaError(w, err)
		return
	}
	items := make([]sourceView, 0, len(list))
	for _, s := range list {
		items = append(items, newSourceView(s))
	}
	writeJSON(w, http.StatusOK, struct {
		Items      []sourceView `json:"items"`
		NextCursor *string      `json:"next_cursor"`
	}{Items: items})
}

func (a *api) addSource(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	var in struct{ Label, Path string }
	if !readJSON(w, r, &in) {
		return
	}
	src, err := a.lib.AddSource(sess.UserID, in.Label, in.Path)
	if err != nil {
		a.writeMediaError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, newSourceView(src))
}

func (a *api) deleteSource(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	if err := a.lib.DeleteSource(sess.UserID, r.PathValue("id")); err != nil {
		a.writeMediaError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) scanSource(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	if err := a.lib.ScanSource(sess.UserID, r.PathValue("id")); err != nil {
		a.writeMediaError(w, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func (a *api) patchSource(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	var in struct {
		AllowDiskDelete *bool `json:"allow_disk_delete"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.AllowDiskDelete == nil {
		writeProblem(w, http.StatusBadRequest, "invalid_request", "Nothing to change.")
		return
	}
	src, err := a.lib.SetAllowDiskDelete(sess.UserID, r.PathValue("id"), *in.AllowDiskDelete)
	if err != nil {
		a.writeMediaError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, newSourceView(src))
}
