package media

import (
	"bytes"
	"errors"
	"slices"
	"testing"
)

func listIDs(t testing.TB, lib *Library, p ListParams) []string {
	t.Helper()
	p.Sort, p.Order = "added", "asc"
	return listAll(t, lib, p)
}

func TestFavoriteTrashAndRestoreAreIdempotentAndStayWithTheUser(t *testing.T) {
	lib, db, _ := newLibrary(t)
	mustExec(t, db, `INSERT INTO users (id, name, password_hash, created_at) VALUES ('v', 'v', 'x', 0)`)
	insertRow(t, db, row{id: "a"})
	insertRow(t, db, row{id: "b"})
	insertRow(t, db, row{id: "x", status: "excluded"})
	insertRow(t, db, row{id: "other", user: "v"})
	all := []string{"a", "b", "x", "other"}

	for i := 0; i < 2; i++ { // the second round changes nothing
		if err := lib.SetFavorite("u", all, true); err != nil {
			t.Fatal(err)
		}
	}
	if got := listIDs(t, lib, ListParams{Favorite: true}); !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("favorites %v", got)
	}
	if err := lib.SetFavorite("u", []string{"a"}, false); err != nil {
		t.Fatal(err)
	}
	if got := listIDs(t, lib, ListParams{Favorite: true}); !slices.Equal(got, []string{"b"}) {
		t.Fatalf("favorites after removing one: %v", got)
	}

	for i := 0; i < 2; i++ {
		if err := lib.Trash("u", all); err != nil {
			t.Fatal(err)
		}
	}
	if got := listIDs(t, lib, ListParams{}); len(got) != 0 {
		t.Fatalf("still listed: %v", got)
	}
	if got := listIDs(t, lib, ListParams{Trash: true}); !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("trash %v", got)
	}
	if err := lib.Restore("u", []string{"a", "x", "other"}); err != nil {
		t.Fatal(err)
	}
	if got := listIDs(t, lib, ListParams{}); !slices.Equal(got, []string{"a"}) {
		t.Fatalf("restored %v", got)
	}

	var otherFav, otherTrashed, excluded bool
	db.QueryRow(`SELECT is_favorite, deleted_at IS NOT NULL FROM media WHERE id = 'other'`).Scan(&otherFav, &otherTrashed)
	db.QueryRow(`SELECT is_favorite OR deleted_at IS NOT NULL FROM media WHERE id = 'x'`).Scan(&excluded)
	if otherFav || otherTrashed || excluded {
		t.Errorf("another user's media or an excluded one was changed: %v %v %v", otherFav, otherTrashed, excluded)
	}
}

func TestUploadingTheContentOfATrashedMediaRestoresIt(t *testing.T) {
	lib, _, _ := newLibrary(t)
	m := upload(t, lib, pngFile(1))
	lib.Trash("u", []string{m.ID})

	found, err := lib.Exists("u", []string{m.SHA256})
	if err != nil || found[m.SHA256] != (Present{ID: m.ID, InTrash: true}) {
		t.Fatalf("Exists = %v, %v; want the media, in the trash", found, err)
	}
	for round, wantRestored := range []bool{true, false} { // the second upload has nothing left to restore
		_, err := lib.Upload("u", "again.png", bytes.NewReader(pngFile(1)))
		var dup *DuplicateError
		if !errors.As(err, &dup) || dup.ID != m.ID || dup.Restored != wantRestored {
			t.Fatalf("upload %d: %v, want a duplicate of %s with restored = %v", round, err, m.ID, wantRestored)
		}
	}
	if got := listIDs(t, lib, ListParams{}); !slices.Equal(got, []string{m.ID}) {
		t.Errorf("the library shows %v, want the restored media", got)
	}
	if found, _ := lib.Exists("u", []string{m.SHA256}); found[m.SHA256].InTrash {
		t.Error("Exists still says it is in the trash")
	}
}

func TestEmptyBatchesAndAnUnknownIDChangeNothing(t *testing.T) {
	lib, db, _ := newLibrary(t)
	insertRow(t, db, row{id: "a"})
	for _, ids := range [][]string{nil, {"nope"}} {
		if err := lib.Trash("u", ids); err != nil {
			t.Fatal(err)
		}
	}
	if got := listIDs(t, lib, ListParams{}); !slices.Equal(got, []string{"a"}) {
		t.Fatalf("got %v", got)
	}
}
