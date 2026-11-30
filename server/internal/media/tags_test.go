package media

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestTagsAreCreatedRenamedAndDeleted(t *testing.T) {
	lib, db, _ := newLibrary(t)
	insertRow(t, db, row{id: "a"})

	cars, err := lib.CreateTag("u", "  Cars ", "#ff0000")
	if err != nil || cars.Name != "Cars" {
		t.Fatalf("CreateTag = %+v, %v", cars, err)
	}
	if _, err := lib.CreateTag("u", "cars", "#00ff00"); !errors.Is(err, ErrExists) {
		t.Errorf("the same name in another case: %v, want ErrExists", err)
	}
	trips, err := lib.CreateTag("u", "Trips", "#0000ff")
	if err != nil {
		t.Fatal(err)
	}
	if list, _ := lib.Tags("u"); len(list) != 2 || list[0].ID != cars.ID {
		t.Errorf("Tags = %+v, want Cars then Trips", list)
	}

	name := "TRIPS 2024"
	if got, err := lib.UpdateTag("u", trips.ID, &name, nil); err != nil || got.Name != name || got.Color != "#0000ff" {
		t.Errorf("rename: %+v, %v", got, err)
	}
	other := "cars"
	if _, err := lib.UpdateTag("u", trips.ID, &other, nil); !errors.Is(err, ErrExists) {
		t.Errorf("rename onto another tag: %v, want ErrExists", err)
	}
	if _, err := lib.UpdateTag("u", trips.ID, &trips.Name, nil); err != nil { // a tag may keep its own name
		t.Errorf("rename to itself: %v", err)
	}

	if err := lib.TagMedia("u", cars.ID, []string{"a"}); err != nil {
		t.Fatal(err)
	}
	if err := lib.DeleteTag("u", cars.ID); err != nil {
		t.Fatal(err)
	}
	if n := query[int](t, db, `SELECT COUNT(*) FROM media_tags`); n != 0 {
		t.Error("the links of a deleted tag are left")
	}
	if n := query[int](t, db, `SELECT COUNT(*) FROM media`); n != 1 {
		t.Error("deleting a tag deleted media")
	}
	if err := lib.DeleteTag("u", cars.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleting twice: %v, want ErrNotFound", err)
	}
}

func TestTagsRefuseBadNamesAndColors(t *testing.T) {
	lib, _, _ := newLibrary(t)
	for name, c := range map[string]struct{ name, color string }{
		"empty name":      {"  ", "#000000"},
		"long name":       {strings.Repeat("x", maxLabelRunes+1), "#000000"},
		"control":         {"a\nb", "#000000"},
		"no color":        {"x", ""},
		"named color":     {"x", "red"},
		"short hex color": {"x", "#fff"},
	} {
		if _, err := lib.CreateTag("u", c.name, c.color); !errors.Is(err, ErrInvalidRequest) {
			t.Errorf("%s: %v, want ErrInvalidRequest", name, err)
		}
	}
}

func TestTaggingIsIdempotentAndStaysWithTheUser(t *testing.T) {
	lib, db, _ := newLibrary(t)
	mustExec(t, db, `INSERT INTO users (id, name, password_hash, created_at) VALUES ('v', 'v', 'x', 0)`)
	insertRow(t, db, row{id: "a"})
	insertRow(t, db, row{id: "b"})
	insertRow(t, db, row{id: "x", status: "excluded"})
	insertRow(t, db, row{id: "other", user: "v"})
	tag, _ := lib.CreateTag("u", "T", "#000000")
	foreign, _ := lib.CreateTag("v", "T", "#000000") // each user has their own names

	for i := 0; i < 2; i++ {
		if err := lib.TagMedia("u", tag.ID, []string{"a", "x", "other", "nope"}); err != nil {
			t.Fatal(err)
		}
	}
	if got := listIDs(t, lib, ListParams{Tags: []string{tag.ID}}); !slices.Equal(got, []string{"a"}) {
		t.Fatalf("tagged: %v", got)
	}
	if err := lib.TagMedia("u", foreign.ID, []string{"a"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("another user's tag: %v, want ErrNotFound", err)
	}
	if ids, _ := lib.MediaTags("u", "a"); !slices.Equal(ids, []string{tag.ID}) {
		t.Errorf("MediaTags = %v", ids)
	}
	if err := lib.UntagMedia("u", tag.ID, []string{"a", "b"}); err != nil {
		t.Fatal(err)
	}
	if got := listIDs(t, lib, ListParams{Tags: []string{tag.ID}}); len(got) != 0 {
		t.Errorf("still tagged: %v", got)
	}
}
