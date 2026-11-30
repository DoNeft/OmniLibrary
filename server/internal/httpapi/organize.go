package httpapi

import (
	"net/http"
	"time"

	"github.com/DoNeft/OmniLibrary/server/internal/auth"
	"github.com/DoNeft/OmniLibrary/server/internal/media"
)

type tagView struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

type albumView struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	CoverMediaID *string   `json:"cover_media_id"`
	CreatedAt    time.Time `json:"created_at"`
	MediaCount   int       `json:"media_count"`
}

func newAlbumView(a media.Album) albumView {
	v := albumView{ID: a.ID, Name: a.Name, CreatedAt: a.CreatedAt.UTC(), MediaCount: a.MediaCount}
	if a.CoverMediaID != "" {
		v.CoverMediaID = &a.CoverMediaID
	}
	return v
}

func (a *api) listTags(w http.ResponseWriter, _ *http.Request, sess auth.Session) {
	tags, err := a.lib.Tags(sess.UserID)
	if err != nil {
		a.writeMediaError(w, err)
		return
	}
	items := make([]tagView, 0, len(tags))
	for _, t := range tags {
		items = append(items, tagView(t))
	}
	writeJSON(w, http.StatusOK, struct {
		Items      []tagView `json:"items"`
		NextCursor *string   `json:"next_cursor"`
	}{Items: items})
}

func (a *api) createTag(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	var in struct{ Name, Color string }
	if !readJSON(w, r, &in) {
		return
	}
	t, err := a.lib.CreateTag(sess.UserID, in.Name, in.Color)
	if err != nil {
		a.writeMediaError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, tagView(t))
}

func (a *api) patchTag(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	var in struct{ Name, Color *string }
	if !readJSON(w, r, &in) {
		return
	}
	t, err := a.lib.UpdateTag(sess.UserID, r.PathValue("id"), in.Name, in.Color)
	if err != nil {
		a.writeMediaError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, tagView(t))
}

func (a *api) deleteTag(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	a.noContent(w, a.lib.DeleteTag(sess.UserID, r.PathValue("id")))
}

func (a *api) listAlbums(w http.ResponseWriter, _ *http.Request, sess auth.Session) {
	albums, err := a.lib.Albums(sess.UserID)
	if err != nil {
		a.writeMediaError(w, err)
		return
	}
	items := make([]albumView, 0, len(albums))
	for _, al := range albums {
		items = append(items, newAlbumView(al))
	}
	writeJSON(w, http.StatusOK, struct {
		Items      []albumView `json:"items"`
		NextCursor *string     `json:"next_cursor"`
	}{Items: items})
}

func (a *api) createAlbum(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	var in struct{ Name string }
	if !readJSON(w, r, &in) {
		return
	}
	al, err := a.lib.CreateAlbum(sess.UserID, in.Name)
	if err != nil {
		a.writeMediaError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, newAlbumView(al))
}

// patchAlbum renames an album and sets its cover; "" as a cover clears it.
func (a *api) patchAlbum(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	var in struct {
		Name         *string
		CoverMediaID *string `json:"cover_media_id"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	al, err := a.lib.UpdateAlbum(sess.UserID, r.PathValue("id"), in.Name, in.CoverMediaID)
	if err != nil {
		a.writeMediaError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, newAlbumView(al))
}

func (a *api) deleteAlbum(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	a.noContent(w, a.lib.DeleteAlbum(sess.UserID, r.PathValue("id")))
}

func (a *api) addToAlbum(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	a.albumMedia(w, r, sess, a.lib.AddToAlbum)
}

func (a *api) removeFromAlbum(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	a.albumMedia(w, r, sess, a.lib.RemoveFromAlbum)
}

func (a *api) albumMedia(w http.ResponseWriter, r *http.Request, sess auth.Session, do func(user, album string, ids []string) error) {
	var in struct{ IDs []string }
	if !readJSONLimit(w, r, &in, maxBatchBody) {
		return
	}
	if len(in.IDs) == 0 || len(in.IDs) > maxBatchIDs {
		writeProblem(w, http.StatusBadRequest, "invalid_request", "Send between 1 and 1000 ids.")
		return
	}
	a.noContent(w, do(sess.UserID, r.PathValue("id"), in.IDs))
}

// noContent answers 204, or the answer to err.
func (a *api) noContent(w http.ResponseWriter, err error) {
	if err != nil {
		a.writeMediaError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
