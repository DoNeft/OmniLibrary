package httpapi

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"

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
