package media

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func purgeAll(t *testing.T, lib *Library) int {
	t.Helper()
	n, err := lib.PurgeTrash(time.Now().Add(time.Minute), "u")
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// tagAndAlbum puts a media in a tag, an album and the cover of that album.
func tagAndAlbum(t *testing.T, db *sql.DB, id string) {
	t.Helper()
	mustExec(t, db, `INSERT OR IGNORE INTO tags (id, user_id, name, name_key, color) VALUES ('t', 'u', 'T', 't', '#000')`)
	mustExec(t, db, `INSERT OR IGNORE INTO albums (id, user_id, name, created_at) VALUES ('al', 'u', 'A', 0)`)
	mustExec(t, db, `INSERT INTO media_tags (media_id, tag_id) VALUES (?, 't')`, id)
	mustExec(t, db, `INSERT INTO album_media (album_id, media_id, added_at) VALUES ('al', ?, 0)`, id)
	mustExec(t, db, `UPDATE albums SET cover_media_id = ? WHERE id = 'al'`, id)
}

func TestPurgeDeletesAManagedFileItsPreviewsAndItsLinks(t *testing.T) {
	lib, db, dir := newLibrary(t)
	gone, kept := upload(t, lib, pngFile(1)), upload(t, lib, pngFile(2))
	tagAndAlbum(t, db, gone.ID)
	cache := filepath.Join(dir, "cache", gone.ID)
	if err := os.MkdirAll(cache, 0o700); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(cache, "thumb.webp"), []byte("x"), 0o600)
	file := filepath.Join(dir, "library", gone.ID[:2], gone.ID[2:4], gone.ID+".png")
	if !exists(file) {
		t.Fatal("test setup: the uploaded file is not where expected")
	}

	if err := lib.Trash("u", []string{gone.ID}); err != nil {
		t.Fatal(err)
	}
	if n, err := lib.PurgeTrash(time.Now().Add(-time.Hour), "u"); err != nil || n != 0 {
		t.Fatalf("purge of what is too recent: %d, %v", n, err)
	}
	if n := purgeAll(t, lib); n != 1 {
		t.Fatalf("purged %d, want 1", n)
	}

	if exists(file) || exists(cache) {
		t.Error("the file or its previews are still on disk")
	}
	if n := query[int](t, db, `SELECT COUNT(*) FROM media WHERE id = ?`, gone.ID); n != 0 {
		t.Error("the row is still there")
	}
	if n := query[int](t, db, `SELECT COUNT(*) FROM media_tags`) + query[int](t, db, `SELECT COUNT(*) FROM album_media`); n != 0 {
		t.Error("tag or album links are left")
	}
	if cover := query[sql.NullString](t, db, `SELECT cover_media_id FROM albums WHERE id = 'al'`); cover.Valid {
		t.Error("the album still has the purged media as its cover")
	}
	if _, err := lib.Get("u", kept.ID); err != nil {
		t.Errorf("an untouched media: %v", err)
	}
}

func TestPurgeOfAnOriginalLetsItsDuplicateTakeItsPlace(t *testing.T) {
	lib, db, _ := newLibraryWith(t, &fakeThumbnailer{info: picture()})
	original := upload(t, lib, pngFile(1))
	src, srcDir := newSource(t, lib, db)
	writeFile(t, filepath.Join(srcDir, "copy.png"), pngFile(1), time.Unix(1_700_000_000, 0))
	if err := lib.ScanSource("u", src); err != nil {
		t.Fatal(err)
	}
	runQueue(t, lib, db)
	copyID := query[string](t, db, `SELECT id FROM media WHERE source_id = ?`, src)
	if got := query[sql.NullString](t, db, `SELECT duplicate_of FROM media WHERE id = ?`, copyID); got.String != original.ID {
		t.Fatalf("test setup: the copy points at %q", got.String)
	}

	lib.Trash("u", []string{original.ID})
	if n := purgeAll(t, lib); n != 1 {
		t.Fatalf("purged %d, want 1", n)
	}
	if got := query[sql.NullString](t, db, `SELECT duplicate_of FROM media WHERE id = ?`, copyID); got.Valid {
		t.Errorf("the copy still points at %q", got.String)
	}
	if !exists(filepath.Join(srcDir, "copy.png")) {
		t.Error("an external file was touched")
	}
	if ids := listIDs(t, lib, ListParams{}); len(ids) != 1 || ids[0] != copyID {
		t.Errorf("the library shows %v, want only the copy", ids)
	}
}

func TestPurgeOfAnExternalFileExcludesItAndKeepsTheFile(t *testing.T) {
	lib, db, dir := newLibraryWith(t, &fakeThumbnailer{info: picture()})
	src, srcDir := newSource(t, lib, db)
	mtime := time.Unix(1_700_000_000, 0)
	writeFile(t, filepath.Join(srcDir, "a.png"), pngFile(1), mtime)
	writeFile(t, filepath.Join(srcDir, "b.png"), pngFile(2), mtime)
	if err := lib.ScanSource("u", src); err != nil {
		t.Fatal(err)
	}
	runQueue(t, lib, db)
	id := query[string](t, db, `SELECT id FROM media WHERE rel_path = 'a.png'`)
	tagAndAlbum(t, db, id)
	cache := filepath.Join(dir, "cache", id)
	if !exists(cache) {
		t.Fatal("test setup: no previews")
	}

	lib.Trash("u", []string{id})
	purgeAll(t, lib)

	if !exists(filepath.Join(srcDir, "a.png")) {
		t.Fatal("the file was deleted although the source does not allow it")
	}
	if exists(cache) {
		t.Error("the previews are still on disk")
	}
	if st := query[string](t, db, `SELECT status FROM media WHERE id = ?`, id); st != "excluded" {
		t.Errorf("status %q, want excluded", st)
	}
	if sum := query[sql.NullString](t, db, `SELECT sha256 FROM media WHERE id = ?`, id); sum.Valid {
		t.Error("an excluded media keeps its hash, which would refuse the same content for ever")
	}
	if n := query[int](t, db, `SELECT COUNT(*) FROM media_tags`) + query[int](t, db, `SELECT COUNT(*) FROM album_media`); n != 0 {
		t.Error("tag or album links are left")
	}
	if _, err := lib.Get("u", id); err == nil {
		t.Error("an excluded media can still be read")
	}
	if found, _ := lib.Exists("u", []string{hashOf(pngFile(1))}); len(found) != 0 {
		t.Errorf("an excluded media is reported as present: %v", found)
	}

	// A rescan neither brings it back nor touches its row.
	if err := lib.scan(t.Context(), src); err != nil {
		t.Fatal(err)
	}
	runQueue(t, lib, db)
	if st := query[string](t, db, `SELECT status FROM media WHERE id = ?`, id); st != "excluded" {
		t.Errorf("after a rescan: status %q, want excluded", st)
	}
	if ids := listIDs(t, lib, ListParams{}); len(ids) != 1 {
		t.Errorf("the library shows %v, want only b.png", ids)
	}
}

func TestPurgeDeletesTheFileOfASourceThatAllowsIt(t *testing.T) {
	lib, db, _ := newLibraryWith(t, &fakeThumbnailer{info: picture()})
	src, srcDir := newSource(t, lib, db)
	writeFile(t, filepath.Join(srcDir, "a.png"), pngFile(1), time.Unix(1_700_000_000, 0))
	if err := lib.ScanSource("u", src); err != nil {
		t.Fatal(err)
	}
	runQueue(t, lib, db)
	mustExec(t, db, `UPDATE sources SET allow_disk_delete = 1`)
	id := query[string](t, db, `SELECT id FROM media`)

	lib.Trash("u", []string{id})
	purgeAll(t, lib)

	if exists(filepath.Join(srcDir, "a.png")) {
		t.Error("the file is still on disk")
	}
	if n := query[int](t, db, `SELECT COUNT(*) FROM media`); n != 0 {
		t.Errorf("%d rows left, want none: the file is gone, nothing to exclude", n)
	}
}

func TestPurgeOfAPendingMediaCannotBeUndoneByItsQueuedJobs(t *testing.T) {
	lib, db, _ := newLibraryWith(t, &fakeThumbnailer{info: picture()})
	src, srcDir := newSource(t, lib, db)
	writeFile(t, filepath.Join(srcDir, "a.png"), pngFile(1), time.Unix(1_700_000_000, 0))
	if err := lib.scan(t.Context(), src); err != nil { // indexes without running the jobs it queues
		t.Fatal(err)
	}
	id := query[string](t, db, `SELECT id FROM media`) // still pending: its hash job is queued
	if n := query[int](t, db, `SELECT COUNT(*) FROM jobs WHERE media_id = ?`, id); n != 1 {
		t.Fatalf("test setup: %d jobs queued", n)
	}

	lib.Trash("u", []string{id})
	purgeAll(t, lib)
	runQueue(t, lib, db)

	if st := query[string](t, db, `SELECT status FROM media WHERE id = ?`, id); st != "excluded" {
		t.Errorf("status %q, want excluded", st)
	}
	if sum := query[sql.NullString](t, db, `SELECT sha256 FROM media WHERE id = ?`, id); sum.Valid {
		t.Error("a queued job gave the excluded media its hash back")
	}
}

// A job that was already running when the media was purged finishes later.
func TestAJobStillRunningCannotChangeAnExcludedMedia(t *testing.T) {
	lib, db, _ := newLibraryWith(t, &fakeThumbnailer{info: picture()})
	src, srcDir := newSource(t, lib, db)
	writeFile(t, filepath.Join(srcDir, "a.png"), pngFile(1), time.Unix(1_700_000_000, 0))
	if err := lib.scan(t.Context(), src); err != nil {
		t.Fatal(err)
	}
	id := query[string](t, db, `SELECT id FROM media`)
	lib.Trash("u", []string{id})
	purgeAll(t, lib)

	if err := lib.hash(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	if err := lib.setStatus(id, "missing"); err != nil {
		t.Fatal(err)
	}
	if err := lib.probe(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	if err := lib.renderThumbs(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	if n := query[int](t, db, `SELECT COUNT(*) FROM jobs WHERE media_id = ?`, id); n != 0 {
		t.Errorf("%d jobs were queued for an excluded media", n)
	}
	if st := query[string](t, db, `SELECT status FROM media WHERE id = ?`, id); st != "excluded" {
		t.Errorf("status %q, want excluded", st)
	}
	if sum := query[sql.NullString](t, db, `SELECT sha256 FROM media WHERE id = ?`, id); sum.Valid {
		t.Error("the excluded media got a hash")
	}
}

// An empty user must not mean "everybody": only the scheduled purge has that scope.
func TestPurgeTrashNeedsAUser(t *testing.T) {
	lib, db, _ := newLibrary(t)
	insertRow(t, db, row{id: "a", trashed: true})
	if n, err := lib.PurgeTrash(time.Now().Add(time.Minute), ""); err == nil || n != 0 {
		t.Errorf("PurgeTrash without a user = %d, %v; want an error", n, err)
	}
	if n := query[int](t, db, `SELECT COUNT(*) FROM media`); n != 1 {
		t.Error("a purge without a user removed media")
	}
}

func TestPurgeSkipsAMediaRestoredMeanwhile(t *testing.T) {
	lib, db, _ := newLibrary(t)
	insertRow(t, db, row{id: "a", trashed: true})
	insertRow(t, db, row{id: "b", trashed: true})
	lib.Restore("u", []string{"a"})
	if n := purgeAll(t, lib); n != 1 {
		t.Errorf("purged %d, want only b", n)
	}
	if n := query[int](t, db, `SELECT COUNT(*) FROM media WHERE id = 'a'`); n != 1 {
		t.Error("a restored media was purged")
	}
}

// The scan follows a link that stays inside the source, and stores the link's
// own path. Deleting "the file of the link" must remove the link and nothing
// else: its target is another media, which nobody put in the trash.
func TestPurgeThatDeletesFromDiskRemovesALinkAndNotItsTarget(t *testing.T) {
	for _, linkIsTheOriginal := range []bool{false, true} {
		lib, db, _ := newLibraryWith(t, &fakeThumbnailer{info: picture()})
		src, srcDir := newSource(t, lib, db)
		mtime := time.Unix(1_700_000_000, 0)
		writeFile(t, filepath.Join(srcDir, "a.png"), pngFile(1), mtime)
		symlink(t, filepath.Join(srcDir, "a.png"), filepath.Join(srcDir, "link.png"))
		if err := lib.ScanSource("u", src); err != nil {
			t.Fatal(err)
		}
		runQueue(t, lib, db)
		mustExec(t, db, `UPDATE sources SET allow_disk_delete = 1`)

		// Either the link or its target is the original of the pair.
		first, second := "a.png", "link.png"
		if linkIsTheOriginal {
			first, second = second, first
		}
		mustExec(t, db, `UPDATE media SET duplicate_of = NULL, sha256 = NULL`)
		mustExec(t, db, `UPDATE media SET sha256 = ? WHERE rel_path = ?`, hashOf(pngFile(1)), first)
		mustExec(t, db, `UPDATE media SET duplicate_of = (SELECT id FROM media WHERE rel_path = ?), sha256 = ? WHERE rel_path = ?`,
			first, hashOf(pngFile(1)), second)
		link := query[string](t, db, `SELECT id FROM media WHERE rel_path = 'link.png'`)

		lib.Trash("u", []string{link})
		purgeAll(t, lib)

		if !exists(filepath.Join(srcDir, "a.png")) {
			t.Fatalf("link is the original = %v: the target of the link was deleted from disk", linkIsTheOriginal)
		}
		if _, err := os.Lstat(filepath.Join(srcDir, "link.png")); err == nil {
			t.Errorf("link is the original = %v: the link itself is still there", linkIsTheOriginal)
		}
		if st := query[string](t, db, `SELECT status FROM media WHERE rel_path = 'a.png'`); st == "missing" || st == "excluded" {
			t.Errorf("link is the original = %v: the target is now %s", linkIsTheOriginal, st)
		}
	}
}
