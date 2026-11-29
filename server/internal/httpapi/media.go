package httpapi

import (
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/DoNeft/OmniLibrary/server/internal/auth"
	"github.com/DoNeft/OmniLibrary/server/internal/media"
)

const (
	maxExistsHashes = 1000
	// 1000 hashes of 64 characters, with their quotes and commas, fit in 70 KB.
	maxExistsBody = 128 << 10
	// Room for the other parts of the form around the file.
	multipartSlack = 1 << 20
)

// admin runs next only for an administrator.
func (a *api) admin(next sessionHandler) http.Handler {
	return a.private(func(w http.ResponseWriter, r *http.Request, sess auth.Session) {
		if !sess.IsAdmin {
			writeProblem(w, http.StatusForbidden, "forbidden", "Only an administrator can do this.")
			return
		}
		next(w, r, sess)
	})
}

type mediaView struct {
	ID           string `json:"id"`
	Kind         string `json:"kind"`
	Mime         string `json:"mime"`
	OriginalName string `json:"original_name"`
	SizeBytes    int64  `json:"size_bytes"`
	SHA256       string `json:"sha256"`
	Status       string `json:"status"`
}

// upload stores the "file" part of a multipart form. The form is read as a
// stream, never buffered, and the client's file name is only kept as a label.
func (a *api) upload(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	r.Body = http.MaxBytesReader(w, r.Body, a.lib.MaxUpload()+multipartSlack)
	form, err := r.MultipartReader()
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid_request", "The request body is not valid.")
		return
	}
	for {
		part, err := form.NextPart()
		if errors.Is(err, io.EOF) {
			writeProblem(w, http.StatusBadRequest, "invalid_request", "The form has no file.")
			return
		}
		if err != nil {
			a.writeMediaError(w, err)
			return
		}
		if part.FormName() != "file" || part.FileName() == "" {
			continue
		}
		m, err := a.lib.Upload(sess.UserID, part.FileName(), part)
		if err != nil {
			a.writeMediaError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, mediaView(m))
		return
	}
}

// exists answers which of the given SHA-256 the library already holds.
func (a *api) exists(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	var in struct{ Hashes []string }
	if !readJSONLimit(w, r, &in, maxExistsBody) {
		return
	}
	if in.Hashes == nil || len(in.Hashes) > maxExistsHashes {
		writeProblem(w, http.StatusBadRequest, "invalid_request", "Send between 0 and 1000 hashes.")
		return
	}
	for i, h := range in.Hashes {
		h = strings.ToLower(h)
		if raw, err := hex.DecodeString(h); err != nil || len(raw) != 32 {
			writeProblem(w, http.StatusBadRequest, "invalid_request", "A hash is not a SHA-256 in hexadecimal.")
			return
		}
		in.Hashes[i] = h
	}
	found, err := a.lib.Exists(sess.UserID, in.Hashes)
	if err != nil {
		a.writeMediaError(w, err)
		return
	}
	type item struct {
		SHA256  string `json:"sha256"`
		MediaID string `json:"media_id"`
	}
	items := make([]item, 0, len(found)) // [] rather than null when empty
	for hash, id := range found {
		items = append(items, item{hash, id})
	}
	writeJSON(w, http.StatusOK, struct {
		Items []item `json:"items"`
	}{items})
}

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

// writeMediaError maps an error of the media package to its HTTP answer, and
// leaves any other error to writeError.
func (a *api) writeMediaError(w http.ResponseWriter, err error) {
	var dup *media.DuplicateError
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &dup):
		writeJSON(w, http.StatusConflict, map[string]any{"error": map[string]string{
			"code": "duplicate", "message": "This file is already in the library.", "media_id": dup.ID}})
	case errors.Is(err, media.ErrUnsupported):
		writeProblem(w, http.StatusUnsupportedMediaType, "unsupported_type", "This type of file is not supported.")
	case errors.Is(err, media.ErrTooLarge), errors.As(err, &tooBig):
		writeProblem(w, http.StatusRequestEntityTooLarge, "too_large", "The file is too large.")
	case errors.Is(err, media.ErrInvalidPath):
		writeProblem(w, http.StatusBadRequest, "invalid_path", err.Error())
	case errors.Is(err, media.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "not_found", "Not found.")
	default:
		writeError(w, a.log, err)
	}
}
