package media

import (
	"errors"
	"slices"
	"testing"
)

func TestAlbumsAreCreatedRenamedAndDeletedWithoutTouchingTheirMedia(t *testing.T) {
	lib, db, _ := newLibrary(t)
	insertRow(t, db, row{id: "a"})
	album, err := lib.CreateAlbum("u", " Holiday ")
	if err != nil || album.Name != "Holiday" || album.ID == "" {
		t.Fatalf("CreateAlbum = %+v, %v", album, err)
	}
	if err := lib.AddToAlbum("u", album.ID, []string{"a"}); err != nil {
		t.Fatal(err)
	}
	name := "Holiday 2024"
	if got, err := lib.UpdateAlbum("u", album.ID, &name, nil); err != nil || got.Name != name {
		t.Errorf("rename: %+v, %v", got, err)
	}
	if err := lib.DeleteAlbum("u", album.ID); err != nil {
		t.Fatal(err)
	}
	if n := query[int](t, db, `SELECT COUNT(*) FROM media`); n != 1 {
		t.Error("deleting an album deleted media")
	}
	if n := query[int](t, db, `SELECT COUNT(*) FROM album_media`); n != 0 {
		t.Error("the links of a deleted album are left")
	}
	if err := lib.DeleteAlbum("u", album.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleting twice: %v, want ErrNotFound", err)
	}
	if _, err := lib.CreateAlbum("u", ""); !errors.Is(err, ErrInvalidRequest) {
		t.Errorf("an album without a name: %v, want ErrInvalidRequest", err)
	}
}

func TestAddingToAnAlbumIsIdempotentAndStaysWithTheUser(t *testing.T) {
	lib, db, _ := newLibrary(t)
	mustExec(t, db, `INSERT INTO users (id, name, password_hash, created_at) VALUES ('v', 'v', 'x', 0)`)
	insertRow(t, db, row{id: "a"})
	insertRow(t, db, row{id: "b"})
	insertRow(t, db, row{id: "other", user: "v"})
	album, _ := lib.CreateAlbum("u", "A")
	foreign, _ := lib.CreateAlbum("v", "A")

	for i := 0; i < 2; i++ { // a media already in the album is no error and no second row
		if err := lib.AddToAlbum("u", album.ID, []string{"a", "b", "other", "nope"}); err != nil {
			t.Fatal(err)
		}
	}
	if got := listIDs(t, lib, ListParams{Album: album.ID}); !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("album: %v", got)
	}
	if err := lib.AddToAlbum("u", foreign.ID, []string{"a"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("another user's album: %v, want ErrNotFound", err)
	}
	if err := lib.RemoveFromAlbum("u", album.ID, []string{"a"}); err != nil {
		t.Fatal(err)
	}
	if got := listIDs(t, lib, ListParams{Album: album.ID}); !slices.Equal(got, []string{"b"}) {
		t.Errorf("after removing a: %v", got)
	}
}

func TestAlbumsCountOnlyTheMediaThatAreVisible(t *testing.T) {
	lib, db, _ := newLibrary(t)
	insertRow(t, db, row{id: "a"})
	insertRow(t, db, row{id: "b", trashed: true})
	album, _ := lib.CreateAlbum("u", "A")
	lib.AddToAlbum("u", album.ID, []string{"a", "b"})

	list, err := lib.Albums("u")
	if err != nil || len(list) != 1 || list[0].MediaCount != 1 {
		t.Fatalf("Albums = %+v, %v; want one album of one visible media", list, err)
	}
}

func TestAnAlbumCoverMustBeOneOfItsMedia(t *testing.T) {
	lib, db, _ := newLibrary(t)
	insertRow(t, db, row{id: "in"})
	insertRow(t, db, row{id: "out"})
	album, _ := lib.CreateAlbum("u", "A")
	lib.AddToAlbum("u", album.ID, []string{"in"})

	cover := "in"
	if got, err := lib.UpdateAlbum("u", album.ID, nil, &cover); err != nil || got.CoverMediaID != "in" {
		t.Fatalf("set the cover: %+v, %v", got, err)
	}
	cover = "out"
	if _, err := lib.UpdateAlbum("u", album.ID, nil, &cover); !errors.Is(err, ErrInvalidRequest) {
		t.Errorf("a cover outside the album: %v, want ErrInvalidRequest", err)
	}
	cover = ""
	if got, err := lib.UpdateAlbum("u", album.ID, nil, &cover); err != nil || got.CoverMediaID != "" {
		t.Errorf("clear the cover: %+v, %v", got, err)
	}
}
