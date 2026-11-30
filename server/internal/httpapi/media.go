package httpapi

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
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
	// An album id is 32 characters; anything much longer is not one.
	maxFieldBytes = 128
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
	Favorite     bool   `json:"favorite"`
	// Null for an original.
	DuplicateOf *string `json:"duplicate_of"`
	// Null until the media has been probed or its previews made.
	Width        *int       `json:"width"`
	Height       *int       `json:"height"`
	DurationMS   *int64     `json:"duration_ms"`
	Date         *time.Time `json:"date"`
	ThumbVersion *int64     `json:"thumb_version"`
}

func newMediaView(m media.Media) mediaView {
	v := mediaView{ID: m.ID, Kind: m.Kind, Mime: m.Mime, OriginalName: m.OriginalName,
		SizeBytes: m.SizeBytes, SHA256: m.SHA256, Status: m.Status, Favorite: m.Favorite}
	if m.DuplicateOf != "" {
		v.DuplicateOf = &m.DuplicateOf
	}
	if m.Width > 0 {
		v.Width, v.Height = &m.Width, &m.Height
	}
	if m.DurationMS > 0 {
		v.DurationMS = &m.DurationMS
	}
	if !m.SortDate.IsZero() {
		d := m.SortDate.UTC()
		v.Date = &d
	}
	if m.ThumbVersion > 0 {
		v.ThumbVersion = &m.ThumbVersion
	}
	return v
}

// upload stores the "file" part of a multipart form. The form is read as a
// stream, never buffered, and the client's file name is only kept as a label.
//
// The optional album_id field puts the file in an album in the same request,
// also when the content was already in the library: that is how an import
// fills an album with files it sends or has sent before. The field may come
// before or after the file; before, a wrong album is refused before the file
// is read.
func (a *api) upload(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	r.Body = http.MaxBytesReader(w, r.Body, a.lib.MaxUpload()+multipartSlack)
	form, err := r.MultipartReader()
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid_request", "The request body is not valid.")
		return
	}
	var albumID string
	var stored media.Media
	var uploadErr error
	received := false
	for {
		part, err := form.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			a.writeMediaError(w, err)
			return
		}
		switch {
		case part.FormName() == "album_id" && part.FileName() == "":
			raw, err := io.ReadAll(io.LimitReader(part, maxFieldBytes))
			if err != nil {
				a.writeMediaError(w, err)
				return
			}
			albumID = string(raw)
			if albumID != "" && !received {
				if _, err := a.lib.Album(sess.UserID, albumID); err != nil {
					a.writeMediaError(w, err)
					return
				}
			}
		case part.FormName() == "file" && part.FileName() != "" && !received:
			received = true
			stored, uploadErr = a.lib.Upload(sess.UserID, part.FileName(), part)
			var dup *media.DuplicateError
			if uploadErr != nil && !errors.As(uploadErr, &dup) {
				a.writeMediaError(w, uploadErr)
				return
			}
		}
	}
	if !received {
		writeProblem(w, http.StatusBadRequest, "invalid_request", "The form has no file.")
		return
	}

	id, dup := stored.ID, (*media.DuplicateError)(nil)
	if errors.As(uploadErr, &dup) {
		id = dup.ID
	}
	if albumID != "" {
		if err := a.lib.AddToAlbum(sess.UserID, albumID, []string{id}); err != nil {
			a.writeMediaError(w, err)
			return
		}
	}
	if dup != nil {
		a.writeMediaError(w, uploadErr)
		return
	}
	writeJSON(w, http.StatusCreated, newMediaView(stored))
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
		InTrash bool   `json:"in_trash"`
	}
	items := make([]item, 0, len(found)) // [] rather than null when empty
	for hash, p := range found {
		items = append(items, item{hash, p.ID, p.InTrash})
	}
	writeJSON(w, http.StatusOK, struct {
		Items []item `json:"items"`
	}{items})
}

func (a *api) getMedia(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	m, err := a.lib.Get(sess.UserID, r.PathValue("id"))
	if err != nil {
		a.writeMediaError(w, err)
		return
	}
	tagIDs, err := a.lib.MediaTags(sess.UserID, m.ID)
	if err != nil {
		a.writeMediaError(w, err)
		return
	}
	if tagIDs == nil {
		tagIDs = []string{} // [] rather than null
	}
	writeJSON(w, http.StatusOK, struct {
		mediaView
		TagIDs []string `json:"tag_ids"`
	}{newMediaView(m), tagIDs})
}

// preview serves the generated thumb or preview of a media. A version of the
// picture never changes, so the app may keep it for ever: it asks for a new URL
// (?v=thumb_version) when the previews are made again.
func (a *api) preview(name string) sessionHandler {
	return func(w http.ResponseWriter, r *http.Request, sess auth.Session) {
		path, version, err := a.lib.Preview(sess.UserID, r.PathValue("id"), name)
		if err != nil {
			a.writeMediaError(w, err)
			return
		}
		a.serveFile(w, r, path, "image/webp", `"`+strconv.FormatInt(version, 10)+`"`,
			"private, max-age=31536000, immutable")
	}
}

// original serves the file as it was stored, with Range requests for video.
func (a *api) original(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	m, path, err := a.lib.Original(sess.UserID, r.PathValue("id"))
	if err != nil {
		a.writeMediaError(w, err)
		return
	}
	// The file of an external folder may be edited: the app checks the ETag.
	a.serveFile(w, r, path, m.Mime, "", "private, no-cache")
}

// serveFile answers with a file, honouring If-None-Match and Range. The
// content type is the one the server detected, never one guessed from the name.
func (a *api) serveFile(w http.ResponseWriter, r *http.Request, path, contentType, etag, cacheControl string) {
	f, err := os.Open(path)
	if err != nil {
		a.writeMediaError(w, media.ErrNotFound)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		writeError(w, a.log, err)
		return
	}
	if etag == "" {
		etag = fmt.Sprintf(`"%x-%x"`, st.Size(), st.ModTime().UnixNano())
	}
	h := w.Header()
	h.Set("Content-Type", contentType)
	h.Set("ETag", etag)
	h.Set("Cache-Control", cacheControl)
	http.ServeContent(w, r, "", st.ModTime(), f)
}

// writeMediaError maps an error of the media package to its HTTP answer, and
// leaves any other error to writeError.
func (a *api) writeMediaError(w http.ResponseWriter, err error) {
	var dup *media.DuplicateError
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &dup):
		writeJSON(w, http.StatusConflict, map[string]any{"error": map[string]any{
			"code": "duplicate", "message": "This file is already in the library.", "media_id": dup.ID,
			"restored": dup.Restored}})
	case errors.Is(err, media.ErrUnsupported):
		writeProblem(w, http.StatusUnsupportedMediaType, "unsupported_type", "This type of file is not supported.")
	case errors.Is(err, media.ErrTooLarge), errors.As(err, &tooBig):
		writeProblem(w, http.StatusRequestEntityTooLarge, "too_large", "The file is too large.")
	case errors.Is(err, media.ErrInvalidPath):
		writeProblem(w, http.StatusBadRequest, "invalid_path", err.Error())
	case errors.Is(err, media.ErrInvalidRequest):
		writeProblem(w, http.StatusBadRequest, "invalid_request", err.Error())
	case errors.Is(err, media.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "not_found", "Not found.")
	case errors.Is(err, media.ErrExists):
		writeProblem(w, http.StatusConflict, "already_exists", "This name is already used.")
	case errors.Is(err, media.ErrNotReady):
		writeProblem(w, http.StatusNotFound, "not_ready", "The preview is not ready yet.")
	case errors.Is(err, media.ErrNoPreview):
		writeProblem(w, http.StatusNotFound, "no_preview", "No preview is available for this file.")
	default:
		writeError(w, a.log, err)
	}
}
