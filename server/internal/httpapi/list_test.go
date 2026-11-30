package httpapi

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"
)

type listAnswer struct {
	Items []struct {
		ID       string `json:"id"`
		Favorite bool   `json:"favorite"`
	} `json:"items"`
	NextCursor *string `json:"next_cursor"`
}

func list(t *testing.T, h http.Handler, token, query string) listAnswer {
	t.Helper()
	rec := get(t, h, "/api/v1/media?"+query, token)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET ?%s = %d %s", query, rec.Code, rec.Body)
	}
	var out listAnswer
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestListAnEmptyLibraryGivesAnEmptyArray(t *testing.T) {
	h, token, _ := configuredEnv(t)
	rec := get(t, h, "/api/v1/media", token)
	if rec.Code != http.StatusOK || rec.Body.String() != `{"items":[],"next_cursor":null}`+"\n" {
		t.Fatalf("%d %q", rec.Code, rec.Body)
	}
}

func TestListFollowsTheCursorToTheLastPage(t *testing.T) {
	h, token, db := configuredEnv(t)
	want := map[string]bool{}
	for i := 0; i < 5; i++ {
		want[uploadID(t, h, token, pngFile(i))] = true
	}
	if _, err := db.Exec(`UPDATE media SET is_favorite = 1 WHERE id = (SELECT MIN(id) FROM media)`); err != nil {
		t.Fatal(err)
	}

	got, favorites, cursor := map[string]bool{}, 0, ""
	for pages := 1; ; pages++ {
		page := list(t, h, token, url.Values{"limit": {"2"}, "cursor": {cursor}}.Encode())
		for _, it := range page.Items {
			if got[it.ID] {
				t.Fatalf("%s listed twice", it.ID)
			}
			got[it.ID] = true
			if it.Favorite {
				favorites++
			}
		}
		if page.NextCursor == nil {
			if pages != 3 {
				t.Fatalf("%d pages, want 3", pages)
			}
			break
		}
		cursor = *page.NextCursor
	}
	if len(got) != len(want) || favorites != 1 {
		t.Fatalf("got %d media with %d favorite, want %d with 1", len(got), favorites, len(want))
	}
}

func TestListFiltersComeFromTheQueryString(t *testing.T) {
	h, token, db := configuredEnv(t)
	id := uploadID(t, h, token, pngFile(1))
	uploadID(t, h, token, pngFile(2))
	if _, err := db.Exec(`UPDATE media SET is_favorite = 1 WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
	if page := list(t, h, token, "favorite=true"); len(page.Items) != 1 || page.Items[0].ID != id {
		t.Errorf("favorite=true gave %+v", page.Items)
	}
	if page := list(t, h, token, "kind=video"); len(page.Items) != 0 {
		t.Errorf("kind=video gave %+v", page.Items)
	}
}

func TestRandomIsAShuffledSliceOfTheLibrary(t *testing.T) {
	h, token, db := configuredEnv(t)
	for i := 0; i < 3; i++ {
		uploadID(t, h, token, pngFile(i))
	}
	if _, err := db.Exec(`UPDATE media SET status = 'ready'`); err != nil { // as if the previews were made
		t.Fatal(err)
	}

	var page struct {
		Items []struct{ ID string }
		Total int
	}
	rec := get(t, h, "/api/v1/media/random?seed=7&offset=1&count=5", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET = %d %s", rec.Code, rec.Body)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil || len(page.Items) != 2 || page.Total != 3 {
		t.Fatalf("page = %+v (%v), want the last 2 of 3", page, err)
	}
	for _, q := range []string{"", "seed=x", "seed=1&offset=-1", "seed=1&count=many", "seed=1&kind=audio"} {
		if rec := get(t, h, "/api/v1/media/random?"+q, token); rec.Code != http.StatusBadRequest {
			t.Errorf("?%s = %d, want 400", q, rec.Code)
		}
	}
}

func TestListRefusesABadQuery(t *testing.T) {
	h, token, _ := configuredEnv(t)
	for _, q := range []string{"sort=colour", "kind=audio", "favorite=maybe", "limit=many", "cursor=!!"} {
		rec := get(t, h, "/api/v1/media?"+q, token)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("?%s = %d, want 400", q, rec.Code)
		}
	}
}
