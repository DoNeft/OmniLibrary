package media

import (
	"database/sql"
	"fmt"
	"math/rand/v2"
	"os"
	"strings"
	"testing"
	"time"
)

const scaleRows = 100_000

// fillLibrary inserts n media with spread dates, names and sizes, in one
// transaction. 1 % are favorites, 0.5 % in the trash, 2 % copies; the tag
// "common" is on 30 % of them and "rare" on 100; the album holds 1000.
func fillLibrary(t testing.TB, db *sql.DB, n int) {
	t.Helper()
	rng := rand.New(rand.NewPCG(1, 2))
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for _, q := range []string{
		`INSERT INTO tags (id, user_id, name, name_key, color) VALUES ('common', 'u', 'common', 'common', '#000000'), ('rare', 'u', 'rare', 'rare', '#000000')`,
		`INSERT INTO albums (id, user_id, name, created_at) VALUES ('album', 'u', 'album', 0)`,
	} {
		if _, err := tx.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	ins, err := tx.Prepare(`INSERT INTO media (id, user_id, kind, mime, origin, rel_path, original_name, size_bytes,
		sort_date, added_at, status, is_favorite, deleted_at, duplicate_of)
		VALUES (?, 'u', ?, 'x/x', 'managed', ?, ?, ?, ?, ?, 'ready', ?, ?, ?)`)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("%032x", i)
		kind := []string{"image", "image", "image", "gif", "video"}[rng.IntN(5)]
		taken := 1_300_000_000 + rng.Int64N(300_000_000)
		var trashed, dup any
		if i%200 == 7 {
			trashed = taken
		}
		if i%50 == 3 {
			dup = fmt.Sprintf("%032x", i-3)
		}
		_, err := ins.Exec(id, kind, id, fmt.Sprintf("IMG_%06d.jpg", rng.IntN(n)), rng.Int64N(20<<20),
			taken, 1_500_000_000+int64(i), i%100 == 0, trashed, dup)
		if err != nil {
			t.Fatal(err)
		}
		if rng.IntN(10) < 3 {
			tx.Exec(`INSERT INTO media_tags (media_id, tag_id) VALUES (?, 'common')`, id)
		}
		if i%1000 == 5 {
			tx.Exec(`INSERT INTO media_tags (media_id, tag_id) VALUES (?, 'rare')`, id)
		}
		if i%100 == 11 {
			tx.Exec(`INSERT INTO album_media (album_id, media_id, added_at) VALUES ('album', ?, 0)`, id)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	// No ANALYZE: the server never runs it, so SQLite plans with its defaults.
}

func plan(t testing.TB, db *sql.DB, q pageQuery) string {
	t.Helper()
	rows, err := db.Query(`EXPLAIN QUERY PLAN `+q.sql, q.args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var lines []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		lines = append(lines, detail)
	}
	return strings.Join(lines, " | ")
}

// overBudget fails the test when something took longer than its budget, but
// only if OMNILIBRARY_BUDGETS is set: a shared CI runner is too noisy for a
// limit in milliseconds, so the plans (deterministic) are what always fails.
func overBudget(t *testing.T, what string, took, budget time.Duration) {
	t.Helper()
	if took > budget && os.Getenv("OMNILIBRARY_BUDGETS") != "" {
		t.Errorf("%s took %s, the budget is %s", what, took, budget)
	}
}

// A page of the library must be read from an index in sort order: a plan with
// a temporary b-tree sorts every matching row for each page, which is what a
// cursor is there to avoid. With OMNILIBRARY_BUDGETS=1 the first page and a
// deep one must also fit in 50 ms, and a slideshow batch in 100 ms (section
// 10). Run with -v for the time of each query.
func TestALargeLibraryIsReadThroughIndexesWithinItsBudgets(t *testing.T) {
	if testing.Short() {
		t.Skip("fills 100 000 rows")
	}
	lib, db, _ := newLibrary(t)
	fillLibrary(t, db, scaleRows)

	deep := map[string]string{}
	for _, sort := range []string{"taken", "added", "name", "size"} {
		items, next, err := lib.List("u", ListParams{Sort: sort, Limit: 500})
		if err != nil || next == "" || len(items) != 500 {
			t.Fatalf("%s: %d items, cursor %q, %v", sort, len(items), next, err)
		}
		deep[sort] = next
	}

	cases := []struct {
		name string
		p    ListParams
	}{
		{"favorites", ListParams{Favorite: true}},
		{"videos", ListParams{Kind: "video"}},
		{"common tag", ListParams{Tags: []string{"common"}}},
		{"rare tag", ListParams{Tags: []string{"rare"}}},
		{"without common tag", ListParams{NotTags: []string{"common"}}},
		{"any tag", ListParams{AnyTags: []string{"common", "rare"}}},
		{"album", ListParams{Album: "album"}},
		{"trash", ListParams{Trash: true}},
		{"duplicates", ListParams{Duplicates: true}},
		{"name search", ListParams{Query: "IMG_0123"}},
	}
	for _, sort := range []string{"taken", "added", "name", "size"} {
		for _, order := range []string{"asc", "desc"} {
			for _, c := range append([]struct {
				name string
				p    ListParams
			}{{"plain", ListParams{}}, {"deep page", ListParams{Cursor: deep[sort]}}}, cases...) {
				p := c.p
				p.Sort, p.Order = sort, order
				if c.name == "deep page" {
					p.Order = "" // the cursor was made with the default direction
				}
				q, err := listQuery("u", p)
				if err != nil {
					t.Fatal(err)
				}
				start := time.Now()
				if _, _, err := lib.List("u", p); err != nil {
					t.Fatal(err)
				}
				took := time.Since(start)
				pl := plan(t, db, q)
				t.Logf("%-5s %-4s %-18s %8s  %s", sort, order, c.name, took.Round(time.Microsecond), pl)

				// The trash is small by nature and is allowed to sort what it finds.
				if c.name != "trash" && (strings.Contains(pl, "TEMP B-TREE") || strings.HasPrefix(pl, "SCAN")) {
					t.Errorf("%s %s %s: plan %q does not read an index in sort order", sort, order, c.name, pl)
				}
				if c.name == "plain" || c.name == "deep page" {
					overBudget(t, sort+" "+order+" "+c.name, took, 50*time.Millisecond)
				}
			}
		}
	}

	start := time.Now()
	items, total, err := lib.Random("u", ListParams{}, 1, 0, 50)
	took := time.Since(start)
	t.Logf("random: %d of %d in %s", len(items), total, took)
	if err != nil || len(items) != 50 {
		t.Fatalf("random: %d items, %v", len(items), err)
	}
	overBudget(t, "a slideshow batch", took, 100*time.Millisecond)
}
