package httpapi

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/DoNeft/OmniLibrary/server/internal/auth"
	"github.com/DoNeft/OmniLibrary/server/internal/media"
)

// listMedia answers one page of the library, filtered and sorted by the query string.
func (a *api) listMedia(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	p, err := listParams(r.URL.Query())
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	items, next, err := a.lib.List(sess.UserID, p)
	if err != nil {
		a.writeMediaError(w, err)
		return
	}
	views := make([]mediaView, 0, len(items)) // [] rather than null when empty
	for _, m := range items {
		views = append(views, newMediaView(m))
	}
	out := struct {
		Items      []mediaView `json:"items"`
		NextCursor *string     `json:"next_cursor"`
	}{Items: views}
	if next != "" {
		out.NextCursor = &next
	}
	writeJSON(w, http.StatusOK, out)
}

// randomMedia answers a slice of a shuffled order that the seed fixes. The
// filters are those of the list; sort and cursor mean nothing here.
func (a *api) randomMedia(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	q := r.URL.Query()
	p, err := listParams(q)
	seed, seedErr := strconv.ParseInt(q.Get("seed"), 10, 64)
	offset, offsetErr := optionalInt(q.Get("offset"))
	count, countErr := optionalInt(q.Get("count"))
	if err = firstError(err, seedErr, offsetErr, countErr); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid_request", "seed, offset and count must be numbers, and seed is required.")
		return
	}
	items, total, err := a.lib.Random(sess.UserID, p, seed, offset, count)
	if err != nil {
		a.writeMediaError(w, err)
		return
	}
	views := make([]mediaView, 0, len(items))
	for _, m := range items {
		views = append(views, newMediaView(m))
	}
	writeJSON(w, http.StatusOK, struct {
		Items []mediaView `json:"items"`
		Total int         `json:"total"`
	}{views, total})
}

func optionalInt(s string) (int, error) {
	if s == "" {
		return 0, nil
	}
	return strconv.Atoi(s)
}

func firstError(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

// maxBatchIDs is how many media one batch may name; the app cuts larger
// selections into several requests.
const (
	maxBatchIDs = 1000
	// 1000 ids of 32 characters, with their quotes and commas, fit in 40 KB.
	maxBatchBody = 128 << 10
)

// findMedia answers 404 and returns false for a media the user does not have.
func (a *api) findMedia(w http.ResponseWriter, r *http.Request, sess auth.Session) (string, bool) {
	id := r.PathValue("id")
	if _, err := a.lib.Get(sess.UserID, id); err != nil {
		a.writeMediaError(w, err)
		return "", false
	}
	return id, true
}

func (a *api) patchMedia(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	var in struct{ Favorite *bool }
	if !readJSON(w, r, &in) {
		return
	}
	if in.Favorite == nil {
		writeProblem(w, http.StatusBadRequest, "invalid_request", "Nothing to change.")
		return
	}
	id, ok := a.findMedia(w, r, sess)
	if !ok {
		return
	}
	if err := a.lib.SetFavorite(sess.UserID, []string{id}, *in.Favorite); err != nil {
		a.writeMediaError(w, err)
		return
	}
	a.getMedia(w, r, sess)
}

// trashMedia and restoreMedia answer 204 even when there was nothing to do.
func (a *api) trashMedia(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	a.change(w, r, sess, a.lib.Trash)
}

func (a *api) restoreMedia(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	a.change(w, r, sess, a.lib.Restore)
}

func (a *api) change(w http.ResponseWriter, r *http.Request, sess auth.Session, do func(string, []string) error) {
	id, ok := a.findMedia(w, r, sess)
	if !ok {
		return
	}
	if err := do(sess.UserID, []string{id}); err != nil {
		a.writeMediaError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// batch applies one action to up to maxBatchIDs media. Ids the user does not
// have are skipped without a word, so a client cannot probe for ids.
func (a *api) batch(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	var in struct {
		Action  string
		IDs     []string
		TagID   string `json:"tag_id"`
		AlbumID string `json:"album_id"`
	}
	if !readJSONLimit(w, r, &in, maxBatchBody) {
		return
	}
	if len(in.IDs) == 0 || len(in.IDs) > maxBatchIDs {
		writeProblem(w, http.StatusBadRequest, "invalid_request", "Send between 1 and 1000 ids.")
		return
	}
	user := sess.UserID
	actions := map[string]struct {
		needs string // "tag_id" or "album_id" when the action works on one
		do    func() error
	}{
		"favorite":     {"", func() error { return a.lib.SetFavorite(user, in.IDs, true) }},
		"unfavorite":   {"", func() error { return a.lib.SetFavorite(user, in.IDs, false) }},
		"trash":        {"", func() error { return a.lib.Trash(user, in.IDs) }},
		"restore":      {"", func() error { return a.lib.Restore(user, in.IDs) }},
		"add_tag":      {"tag_id", func() error { return a.lib.TagMedia(user, in.TagID, in.IDs) }},
		"remove_tag":   {"tag_id", func() error { return a.lib.UntagMedia(user, in.TagID, in.IDs) }},
		"add_album":    {"album_id", func() error { return a.lib.AddToAlbum(user, in.AlbumID, in.IDs) }},
		"remove_album": {"album_id", func() error { return a.lib.RemoveFromAlbum(user, in.AlbumID, in.IDs) }},
	}
	action, ok := actions[in.Action]
	switch {
	case !ok:
		writeProblem(w, http.StatusBadRequest, "invalid_request", "Unknown action.")
	case action.needs == "tag_id" && in.TagID == "", action.needs == "album_id" && in.AlbumID == "":
		writeProblem(w, http.StatusBadRequest, "invalid_request", "This action needs "+action.needs+".")
	default:
		a.noContent(w, action.do())
	}
}

// emptyTrash removes for good everything in the user's trash, now.
func (a *api) emptyTrash(w http.ResponseWriter, _ *http.Request, sess auth.Session) {
	n, err := a.lib.PurgeTrash(time.Now(), sess.UserID)
	if err != nil {
		a.writeMediaError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Purged int `json:"purged"`
	}{n})
}

func (a *api) getSettings(w http.ResponseWriter, _ *http.Request, _ auth.Session) {
	s, err := a.lib.Settings()
	if err != nil {
		a.writeMediaError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s)
}

// putSettings replaces both settings: a missing one is a mistake of the client,
// not a reason to reset it.
func (a *api) putSettings(w http.ResponseWriter, r *http.Request, _ auth.Session) {
	var in struct {
		TrashDays      *int   `json:"trash_days"`
		MaxUploadBytes *int64 `json:"max_upload_bytes"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.TrashDays == nil || in.MaxUploadBytes == nil {
		writeProblem(w, http.StatusBadRequest, "invalid_request", "Send trash_days and max_upload_bytes.")
		return
	}
	s := media.Settings{TrashDays: *in.TrashDays, MaxUploadBytes: *in.MaxUploadBytes}
	if err := a.lib.SetSettings(s); err != nil {
		a.writeMediaError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s)
}

// listParams reads the filters of the library from a query string.
func listParams(q url.Values) (media.ListParams, error) {
	p := media.ListParams{
		Kind: q.Get("kind"), Tags: q["tag"], NotTags: q["not_tag"], AnyTags: q["any_tag"],
		Album: q.Get("album"), Query: q.Get("q"), Sort: q.Get("sort"), Order: q.Get("order"),
		Cursor: q.Get("cursor"),
	}
	for name, flag := range map[string]*bool{"favorite": &p.Favorite, "trash": &p.Trash, "duplicates": &p.Duplicates} {
		if v := q.Get(name); v != "" {
			b, err := strconv.ParseBool(v)
			if err != nil {
				return p, fmt.Errorf("%s must be true or false", name)
			}
			*flag = b
		}
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return p, fmt.Errorf("limit must be a number")
		}
		p.Limit = n
	}
	return p, nil
}
