package media

import (
	"fmt"
	"slices"
	"testing"
)

func randomIDs(t *testing.T, lib *Library, p ListParams, seed int64, offset, count int) ([]string, int) {
	t.Helper()
	items, total, err := lib.Random("u", p, seed, offset, count)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, m := range items {
		ids = append(ids, m.ID)
	}
	return ids, total
}

func TestRandomPagesShowEveryMediaOnceAndRepeatForTheSameSeed(t *testing.T) {
	lib, db, _ := newLibrary(t)
	var all []string
	for i := 0; i < 50; i++ {
		id := fmt.Sprintf("m%02d", i)
		insertRow(t, db, row{id: id, taken: int64(i)})
		all = append(all, id)
	}

	var cycle []string
	for offset := 0; offset < 60; offset += 7 { // pages of 7: the last is short, then empty
		page, total := randomIDs(t, lib, ListParams{}, 42, offset, 7)
		if total != 50 {
			t.Fatalf("total = %d, want 50", total)
		}
		cycle = append(cycle, page...)
	}
	if sorted := slices.Sorted(slices.Values(cycle)); !slices.Equal(sorted, all) {
		t.Fatalf("a cycle showed %d media, want each of the 50 once", len(cycle))
	}
	if slices.Equal(cycle, all) {
		t.Error("the order is not shuffled")
	}

	again, _ := randomIDs(t, lib, ListParams{}, 42, 14, 7)
	if !slices.Equal(again, cycle[14:21]) {
		t.Error("the same seed and offset gave another page")
	}
	other, _ := randomIDs(t, lib, ListParams{}, 43, 0, 50)
	if slices.Equal(other, cycle[:50]) {
		t.Error("another seed gave the same order")
	}
}

func TestRandomOnlyOffersWhatCanBeShown(t *testing.T) {
	lib, db, _ := newLibrary(t)
	insertRow(t, db, row{id: "image"})
	insertRow(t, db, row{id: "video", kind: "video"})
	insertRow(t, db, row{id: "pending", status: "pending"})
	insertRow(t, db, row{id: "failed", status: "failed"})
	insertRow(t, db, row{id: "trashed", trashed: true})
	insertRow(t, db, row{id: "copy", dupOf: "image"})

	all, total := randomIDs(t, lib, ListParams{}, 1, 0, 10)
	if total != 2 || !slices.Contains(all, "image") || !slices.Contains(all, "video") {
		t.Errorf("random = %v (total %d), want the image and the video", all, total)
	}
	videos, _ := randomIDs(t, lib, ListParams{Kind: "video"}, 1, 0, 10)
	if !slices.Equal(videos, []string{"video"}) {
		t.Errorf("videos = %v", videos)
	}
}

func TestRandomBoundsItsPageAndRefusesNegativeValues(t *testing.T) {
	lib, db, _ := newLibrary(t)
	for i := 0; i < maxRandomCount+5; i++ {
		insertRow(t, db, row{id: fmt.Sprintf("m%03d", i)})
	}
	if page, _ := randomIDs(t, lib, ListParams{}, 1, 0, 100000); len(page) != maxRandomCount {
		t.Errorf("a huge count gave %d items, want %d", len(page), maxRandomCount)
	}
	if page, _ := randomIDs(t, lib, ListParams{}, 1, 0, 0); len(page) != defaultRandomCount {
		t.Errorf("no count gave %d items, want %d", len(page), defaultRandomCount)
	}
	if _, _, err := lib.Random("u", ListParams{}, 1, -1, 10); err == nil {
		t.Error("a negative offset was accepted")
	}
}
