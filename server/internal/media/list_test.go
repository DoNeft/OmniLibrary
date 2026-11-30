package media

import (
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"testing"
)

// row is a media row to insert directly, without a file: the list only reads
// the database.
type row struct {
	id, user, name, kind, status, dupOf string
	taken, added, size                  int64
	favorite, trashed                   bool
}

func insertRow(t testing.TB, db *sql.DB, r row) {
	t.Helper()
	if r.user == "" {
		r.user = "u"
	}
	if r.name == "" {
		r.name = r.id
	}
	if r.kind == "" {
		r.kind = "image"
	}
	if r.status == "" {
		r.status = "ready"
	}
	if r.added == 0 {
		r.added = r.taken
	}
	var trashed, dupOf any
	if r.trashed {
		trashed = 1
	}
	if r.dupOf != "" {
		dupOf = r.dupOf
	}
	_, err := db.Exec(`INSERT INTO media (id, user_id, kind, mime, origin, rel_path, original_name, size_bytes,
			sort_date, added_at, status, is_favorite, deleted_at, duplicate_of)
		VALUES (?, ?, ?, 'x/x', 'managed', ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.id, r.user, r.kind, r.id, r.name, r.size, r.taken, r.added, r.status, r.favorite, trashed, dupOf)
	if err != nil {
		t.Fatal(err)
	}
}

func mustExec(t testing.TB, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.Exec(query, args...); err != nil {
		t.Fatal(err)
	}
}

// listAll reads every page, two items at a time so that each cursor is used,
// and returns the ids in the order received.
func listAll(t testing.TB, lib *Library, p ListParams) []string {
	t.Helper()
	p.Limit = 2
	var got []string
	for pages := 0; ; pages++ {
		items, next, err := lib.List("u", p)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range items {
			got = append(got, m.ID)
		}
		if next == "" {
			return got
		}
		if pages > 1000 {
			t.Fatal("the cursor never ends")
		}
		p.Cursor = next
	}
}

func TestListPagesWithoutSkippingOrRepeatingTiedItems(t *testing.T) {
	lib, db, _ := newLibrary(t)
	// Three dates for 25 items: ties run across the page borders.
	type item struct {
		id    string
		taken int64
	}
	var items []item
	for i := 0; i < 25; i++ {
		items = append(items, item{fmt.Sprintf("m%02d", i), int64(i % 3)})
		insertRow(t, db, row{id: items[i].id, taken: items[i].taken})
	}
	// Newest first, then the largest id first.
	sort.Slice(items, func(i, j int) bool {
		if items[i].taken != items[j].taken {
			return items[i].taken > items[j].taken
		}
		return items[i].id > items[j].id
	})
	var want []string
	for _, it := range items {
		want = append(want, it.id)
	}
	if got := listAll(t, lib, ListParams{Sort: "taken"}); !slices.Equal(got, want) {
		t.Fatalf("got  %v\nwant %v", got, want)
	}
}

func TestListSorts(t *testing.T) {
	lib, db, _ := newLibrary(t)
	insertRow(t, db, row{id: "1", name: "banana", taken: 30, added: 10, size: 5})
	insertRow(t, db, row{id: "2", name: "Apple", taken: 10, added: 30, size: 50})
	insertRow(t, db, row{id: "3", name: "cherry", taken: 20, added: 20, size: 500})
	insertRow(t, db, row{id: "4", name: "apple2", taken: 5, added: 5, size: 5})
	for _, c := range []struct {
		sort, order string
		want        []string
	}{
		{"", "", []string{"1", "3", "2", "4"}}, // taken, newest first
		{"taken", "asc", []string{"4", "2", "3", "1"}},
		{"added", "", []string{"2", "3", "1", "4"}},
		{"name", "", []string{"2", "4", "1", "3"}}, // A to Z, without regard to case
		{"name", "desc", []string{"3", "1", "4", "2"}},
		{"size", "", []string{"3", "2", "4", "1"}}, // largest first, ties by id
		{"size", "asc", []string{"1", "4", "2", "3"}},
	} {
		if got := listAll(t, lib, ListParams{Sort: c.sort, Order: c.order}); !slices.Equal(got, c.want) {
			t.Errorf("sort %q order %q: got %v, want %v", c.sort, c.order, got, c.want)
		}
	}
}

func TestListFilters(t *testing.T) {
	lib, db, _ := newLibrary(t)
	mustExec(t, db, `INSERT INTO users (id, name, password_hash, created_at) VALUES ('v', 'v', 'x', 0)`)
	insertRow(t, db, row{id: "a", favorite: true, name: "holiday.png"})
	insertRow(t, db, row{id: "b", kind: "video", name: "100%_sure.mp4"})
	insertRow(t, db, row{id: "c", kind: "gif", trashed: true})
	insertRow(t, db, row{id: "d", dupOf: "a", name: "holiday copy.png"})
	insertRow(t, db, row{id: "e", status: "excluded"})
	insertRow(t, db, row{id: "f", user: "v"})
	insertRow(t, db, row{id: "g", status: "missing"})
	mustExec(t, db, `INSERT INTO tags (id, user_id, name, name_key, color) VALUES ('t1', 'u', 'One', 'one', '#000'), ('t2', 'u', 'Two', 'two', '#000')`)
	mustExec(t, db, `INSERT INTO media_tags (media_id, tag_id) VALUES ('a', 't1'), ('a', 't2'), ('b', 't1'), ('g', 't2')`)
	mustExec(t, db, `INSERT INTO albums (id, user_id, name, created_at) VALUES ('al', 'u', 'Album', 0)`)
	mustExec(t, db, `INSERT INTO album_media (album_id, media_id, added_at) VALUES ('al', 'b', 0), ('al', 'c', 0)`)

	for name, c := range map[string]struct {
		p    ListParams
		want string
	}{
		"nothing":            {ListParams{}, "a b g"}, // no duplicate, trashed, excluded or foreign one
		"missing is listed":  {ListParams{Kind: "image"}, "a g"},
		"kind":               {ListParams{Kind: "video"}, "b"},
		"favorite":           {ListParams{Favorite: true}, "a"},
		"trash":              {ListParams{Trash: true}, "c"},
		"duplicates":         {ListParams{Duplicates: true}, "d"},
		"name":               {ListParams{Query: "HOLIDAY"}, "a"}, // d is a duplicate: hidden
		"percent is literal": {ListParams{Query: "0%_s"}, "b"},
		"underscore only":    {ListParams{Query: "_"}, "b"},
		"tag":                {ListParams{Tags: []string{"t1"}}, "a b"},
		"all tags":           {ListParams{Tags: []string{"t1", "t2"}}, "a"},
		"any tag":            {ListParams{AnyTags: []string{"t1", "t2"}}, "a b g"},
		"without tag":        {ListParams{NotTags: []string{"t1"}}, "g"},
		"tag and without":    {ListParams{Tags: []string{"t2"}, NotTags: []string{"t1"}}, "g"},
		"album":              {ListParams{Album: "al"}, "b"}, // c is in the trash
		"album and trash":    {ListParams{Album: "al", Trash: true}, "c"},
		"unknown tag":        {ListParams{Tags: []string{"nope"}}, ""},
	} {
		c.p.Sort, c.p.Order = "added", "asc" // every added date is 0: the ids decide
		got := strings.Join(listAll(t, lib, c.p), " ")
		if got != c.want {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
}

func TestAListedDuplicateNamesItsOriginal(t *testing.T) {
	lib, db, _ := newLibrary(t)
	insertRow(t, db, row{id: "a"})
	insertRow(t, db, row{id: "b", dupOf: "a"})
	items, _, err := lib.List("u", ListParams{Duplicates: true})
	if err != nil || len(items) != 1 || items[0].DuplicateOf != "a" {
		t.Fatalf("duplicates = %+v, %v; want b pointing at a", items, err)
	}
	if m, err := lib.Get("u", "a"); err != nil || m.DuplicateOf != "" {
		t.Errorf("an original = %+v, %v; want no DuplicateOf", m, err)
	}
}

func TestListRefusesWhatItDoesNotUnderstand(t *testing.T) {
	lib, db, _ := newLibrary(t)
	for i := 0; i < 3; i++ {
		insertRow(t, db, row{id: fmt.Sprint(i), taken: int64(i)})
	}
	_, byName, err := lib.List("u", ListParams{Sort: "name", Limit: 1})
	if err != nil || byName == "" {
		t.Fatalf("cursor %q, error %v", byName, err)
	}
	many := make([]string, maxListTags+1)
	for name, p := range map[string]ListParams{
		"sort":                  {Sort: "colour"},
		"order":                 {Order: "sideways"},
		"kind":                  {Kind: "audio"},
		"garbage cursor":        {Cursor: "!!"},
		"cursor of another":     {Sort: "size", Cursor: byName},
		"cursor of other order": {Sort: "name", Order: "desc", Cursor: byName},
		"too many tags":         {Tags: many},
	} {
		if _, _, err := lib.List("u", p); !errors.Is(err, ErrInvalidRequest) {
			t.Errorf("%s: error %v, want ErrInvalidRequest", name, err)
		}
	}
}

func TestListLimitIsBounded(t *testing.T) {
	lib, db, _ := newLibrary(t)
	for i := 0; i < maxListLimit+5; i++ {
		insertRow(t, db, row{id: fmt.Sprintf("%04d", i), taken: int64(i)})
	}
	for limit, want := range map[int]int{0: defaultListLimit, -3: defaultListLimit, 7: 7, 100000: maxListLimit} {
		items, next, err := lib.List("u", ListParams{Limit: limit})
		if err != nil || len(items) != want || next == "" {
			t.Errorf("limit %d: %d items, cursor %q, error %v; want %d items", limit, len(items), next, err, want)
		}
	}
}
