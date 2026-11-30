package media

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

const (
	defaultListLimit = 100
	maxListLimit     = 500
	// A request with more tags than this is a mistake, and each one costs a subquery.
	maxListTags = 50
)

// ErrInvalidRequest is wrapped by the errors that blame the request, with a
// message that is safe to show the client.
var ErrInvalidRequest = errors.New("invalid request")

// ListParams are the filters, the sort and the position of one page of the library.
type ListParams struct {
	Kind                   string // image, gif or video; empty for all
	Tags, NotTags, AnyTags []string
	Album                  string
	Favorite               bool
	Query                  string // part of the file name
	Trash                  bool   // the trash instead of the library
	Duplicates             bool   // the copies that the library hides
	Sort                   string // taken (default), added, name or size
	Order                  string // asc or desc; each sort has its own default
	Cursor                 string // the next_cursor of the previous page
	Limit                  int
}

// sorts maps a sort to the column that carries it. The names, which people
// read, go from A to Z; the other sorts put the newest and the largest first.
var sorts = map[string]struct {
	column string
	text   bool
	desc   bool // the default direction
}{
	"taken": {"sort_date", false, true},
	"added": {"added_at", false, true},
	"size":  {"size_bytes", false, true},
	"name":  {"original_name COLLATE NOCASE", true, false},
}

// cursor is where a page stopped. It repeats the sort so that a cursor cannot
// be used with another one, which would silently skip or repeat items.
type cursor struct {
	Sort string `json:"s"`
	Desc bool   `json:"d"`
	Num  int64  `json:"n,omitempty"`
	Text string `json:"t,omitempty"`
	ID   string `json:"i"`
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidRequest, fmt.Sprintf(format, args...))
}

// List returns one page of the library, and the cursor of the next one, empty
// on the last page. The pages follow a cursor and never an offset, so that
// reading deep into a large library costs as much as reading its start.
func (l *Library) List(userID string, p ListParams) ([]Media, string, error) {
	q, err := listQuery(userID, p)
	if err != nil {
		return nil, "", err
	}
	p.Sort, p.Limit = q.sort, q.limit
	desc := q.desc

	rows, err := l.db.Query(q.sql, q.args...)
	if err != nil {
		return nil, "", fmt.Errorf("list media: %w", err)
	}
	defer rows.Close()
	var items []Media
	var keys []any // the sort value of each item, for the cursor
	for rows.Next() {
		var k any
		m, err := scanMedia(rows, &k)
		if err != nil {
			return nil, "", fmt.Errorf("read media: %w", err)
		}
		items, keys = append(items, m), append(keys, k)
	}
	if err := rows.Err(); err != nil {
		return nil, "", fmt.Errorf("list media: %w", err)
	}
	if len(items) <= p.Limit {
		return items, "", nil
	}
	// The extra item only told us there is a next page; the cursor is the last one kept.
	c := cursor{Sort: p.Sort, Desc: desc, ID: items[p.Limit-1].ID}
	switch v := keys[p.Limit-1].(type) {
	case int64:
		c.Num = v
	case string:
		c.Text = v
	}
	raw, _ := json.Marshal(c) // a struct of strings and numbers always encodes
	return items[:p.Limit], base64.RawURLEncoding.EncodeToString(raw), nil
}

// pageQuery is the SQL of one page, with what List needs to build the cursor.
type pageQuery struct {
	sql   string
	args  []any
	sort  string
	desc  bool
	limit int
}

// listQuery validates the parameters and builds the query of a page. It asks
// for one item more than the limit, to know whether there is a next page.
func listQuery(userID string, p ListParams) (pageQuery, error) {
	if p.Sort == "" {
		p.Sort = "taken"
	}
	key, ok := sorts[p.Sort]
	if !ok {
		return pageQuery{}, invalid("unknown sort")
	}
	desc := key.desc
	switch p.Order {
	case "":
	case "asc", "desc":
		desc = p.Order == "desc"
	default:
		return pageQuery{}, invalid("unknown order")
	}
	if p.Limit <= 0 {
		p.Limit = defaultListLimit
	}
	p.Limit = min(p.Limit, maxListLimit)

	where, args, err := listFilters(userID, p)
	if err != nil {
		return pageQuery{}, err
	}
	dir, after := "ASC", ">"
	if desc {
		dir, after = "DESC", "<"
	}
	if p.Cursor != "" {
		c, err := decodeCursor(p.Cursor)
		if err != nil || c.Sort != p.Sort || c.Desc != desc {
			return pageQuery{}, invalid("the cursor does not belong to this sort")
		}
		var last any = c.Num
		if key.text {
			last = c.Text
		}
		where = append(where, "("+key.column+", id) "+after+" (?, ?)")
		args = append(args, last, c.ID)
	}
	return pageQuery{
		sql: `SELECT ` + mediaColumns + `, ` + key.column + ` FROM media WHERE ` + strings.Join(where, " AND ") +
			` ORDER BY ` + key.column + ` ` + dir + `, id ` + dir + ` LIMIT ?`,
		args: append(args, p.Limit+1), sort: p.Sort, desc: desc, limit: p.Limit,
	}, nil
}

func decodeCursor(s string) (c cursor, err error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return c, err
	}
	return c, json.Unmarshal(raw, &c)
}

// listFilters returns the conditions of the query and their arguments. Every
// value reaches the database as an argument, never as text.
func listFilters(userID string, p ListParams) (where []string, args []any, err error) {
	where, args = []string{"user_id = ?", "status <> 'excluded'"}, []any{userID}
	switch {
	case p.Trash:
		where = append(where, "deleted_at IS NOT NULL")
	case p.Duplicates:
		where = append(where, "deleted_at IS NULL", "duplicate_of IS NOT NULL")
	default:
		where = append(where, "deleted_at IS NULL", "duplicate_of IS NULL")
	}
	switch p.Kind {
	case "":
	case "image", "gif", "video":
		where, args = append(where, "kind = ?"), append(args, p.Kind)
	default:
		return nil, nil, invalid("unknown kind")
	}
	if p.Favorite {
		where = append(where, "is_favorite = 1")
	}
	if p.Query != "" {
		// The name is searched as written: % and _ are not wildcards for the client.
		escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(p.Query)
		where, args = append(where, `original_name LIKE ? ESCAPE '\'`), append(args, "%"+escaped+"%")
	}
	if len(p.Tags)+len(p.NotTags)+len(p.AnyTags) > maxListTags {
		return nil, nil, invalid("too many tags")
	}
	// "+id" keeps SQLite from looking media up by id. Left alone it picks, for
	// a tag it knows little about, either a walk through the whole sorted index
	// (0.9 s for a tag on 100 of 100 000 media) or a sort of every tagged media
	// (87 ms for 30 000); with the "+" the walk is prefiltered by the subquery
	// and costs 20 to 45 ms in both cases.
	for _, t := range p.Tags {
		where, args = append(where, `+id IN (SELECT media_id FROM media_tags WHERE tag_id = ?)`), append(args, t)
	}
	for _, t := range p.NotTags {
		where, args = append(where, `NOT EXISTS (SELECT 1 FROM media_tags WHERE media_id = media.id AND tag_id = ?)`), append(args, t)
	}
	if len(p.AnyTags) > 0 {
		where = append(where, `+id IN (SELECT media_id FROM media_tags WHERE tag_id IN (`+placeholders(len(p.AnyTags))+`))`)
		for _, t := range p.AnyTags {
			args = append(args, t)
		}
	}
	if p.Album != "" {
		where, args = append(where, `+id IN (SELECT media_id FROM album_media WHERE album_id = ?)`), append(args, p.Album)
	}
	return where, args, nil
}
