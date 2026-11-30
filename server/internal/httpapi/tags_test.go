package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func create(t *testing.T, h http.Handler, token, path, body string) string {
	t.Helper()
	code, out := send(t, h, "POST", path, token, body)
	var v struct{ ID string }
	json.Unmarshal([]byte(out), &v)
	if code != http.StatusCreated || v.ID == "" {
		t.Fatalf("POST %s = %d %s", path, code, out)
	}
	return v.ID
}

func TestTagsLifecycle(t *testing.T) {
	h, token, _ := configuredEnv(t)
	id := create(t, h, token, "/api/v1/tags", `{"name":"Cars","color":"#ff0000"}`)

	if code, body := send(t, h, "POST", "/api/v1/tags", token, `{"name":"cars","color":"#00ff00"}`); code != http.StatusConflict ||
		!strings.Contains(body, `"already_exists"`) {
		t.Errorf("same name = %d %s, want 409 already_exists", code, body)
	}
	for _, body := range []string{`{"name":"","color":"#ff0000"}`, `{"name":"x","color":"red"}`, `nope`} {
		if code, _ := send(t, h, "POST", "/api/v1/tags", token, body); code != http.StatusBadRequest {
			t.Errorf("POST %s = %d, want 400", body, code)
		}
	}

	code, body := send(t, h, "PATCH", "/api/v1/tags/"+id, token, `{"name":"Racing"}`)
	if code != http.StatusOK || !strings.Contains(body, `"Racing"`) || !strings.Contains(body, `"#ff0000"`) {
		t.Errorf("PATCH = %d %s, want the new name and the same color", code, body)
	}
	if _, body := send(t, h, "GET", "/api/v1/tags", token, ""); !strings.Contains(body, `"items":[{"id":"`+id) ||
		!strings.Contains(body, `"next_cursor":null`) {
		t.Errorf("GET = %s", body)
	}
	if code, _ := send(t, h, "DELETE", "/api/v1/tags/"+id, token, ""); code != http.StatusNoContent {
		t.Errorf("DELETE = %d", code)
	}
	for _, method := range []string{"PATCH", "DELETE"} {
		if code, _ := send(t, h, method, "/api/v1/tags/"+id, token, `{"name":"x"}`); code != http.StatusNotFound {
			t.Errorf("%s of a deleted tag = %d, want 404", method, code)
		}
	}
}

func TestAlbumsLifecycle(t *testing.T) {
	h, token, _ := configuredEnv(t)
	media := uploadID(t, h, token, pngFile(1))
	id := create(t, h, token, "/api/v1/albums", `{"name":"Holiday"}`)
	path := "/api/v1/albums/" + id + "/media"

	for i := 0; i < 2; i++ { // adding what is already there is not an error
		if code, body := send(t, h, "POST", path, token, `{"ids":["`+media+`"]}`); code != http.StatusNoContent {
			t.Fatalf("add = %d %s", code, body)
		}
	}
	if got := ids(list(t, h, token, "album="+id)); !slices.Equal(got, []string{media}) {
		t.Fatalf("album = %v", got)
	}
	if _, body := send(t, h, "GET", "/api/v1/albums", token, ""); !strings.Contains(body, `"media_count":1`) {
		t.Errorf("GET /albums = %s, want a count of 1", body)
	}
	if code, body := send(t, h, "PATCH", "/api/v1/albums/"+id, token, `{"cover_media_id":"`+media+`","name":"Trip"}`); code != http.StatusOK ||
		!strings.Contains(body, `"cover_media_id":"`+media+`"`) || !strings.Contains(body, `"Trip"`) {
		t.Errorf("PATCH = %d %s", code, body)
	}
	if code, _ := send(t, h, "DELETE", path, token, `{"ids":["`+media+`"]}`); code != http.StatusNoContent {
		t.Errorf("remove = %d", code)
	}
	if got := ids(list(t, h, token, "album="+id)); len(got) != 0 {
		t.Errorf("album after removal = %v", got)
	}
	if code, _ := send(t, h, "POST", path, token, `{"ids":[]}`); code != http.StatusBadRequest {
		t.Errorf("no ids = %d, want 400", code)
	}
	if code, _ := send(t, h, "DELETE", "/api/v1/albums/"+id, token, ""); code != http.StatusNoContent {
		t.Errorf("DELETE = %d", code)
	}
	if code, _ := send(t, h, "POST", path, token, `{"ids":["`+media+`"]}`); code != http.StatusNotFound {
		t.Errorf("add to a deleted album = %d, want 404", code)
	}
	if code, _ := send(t, h, "GET", "/api/v1/media/"+media, token, ""); code != http.StatusOK {
		t.Errorf("the media is gone with its album: %d", code)
	}
}

func TestBatchTagsAndAlbumsAndTheTagsOfAMedia(t *testing.T) {
	h, token, _ := configuredEnv(t)
	a, b := uploadID(t, h, token, pngFile(1)), uploadID(t, h, token, pngFile(2))
	tag := create(t, h, token, "/api/v1/tags", `{"name":"T","color":"#000000"}`)
	album := create(t, h, token, "/api/v1/albums", `{"name":"A"}`)
	batch := func(body string) int {
		code, _ := send(t, h, "POST", "/api/v1/media/batch", token, body)
		return code
	}

	if code := batch(fmt.Sprintf(`{"action":"add_tag","tag_id":%q,"ids":[%q,%q]}`, tag, a, b)); code != http.StatusNoContent {
		t.Fatalf("add_tag = %d", code)
	}
	if got := ids(list(t, h, token, "tag="+tag)); len(got) != 2 {
		t.Fatalf("tagged: %v", got)
	}
	if _, body := send(t, h, "GET", "/api/v1/media/"+a, token, ""); !strings.Contains(body, `"tag_ids":["`+tag+`"]`) {
		t.Errorf("GET media = %s, want its tag_ids", body)
	}
	if _, body := send(t, h, "GET", "/api/v1/media/"+b, token, ""); strings.Contains(body, `"tag_ids":null`) {
		t.Errorf("a media without tags must say [] and not null: %s", body)
	}
	batch(fmt.Sprintf(`{"action":"remove_tag","tag_id":%q,"ids":[%q]}`, tag, a))
	if got := ids(list(t, h, token, "tag="+tag)); !slices.Equal(got, []string{b}) {
		t.Errorf("after remove_tag: %v", got)
	}
	if code := batch(fmt.Sprintf(`{"action":"add_album","album_id":%q,"ids":[%q,%q]}`, album, a, b)); code != http.StatusNoContent {
		t.Fatalf("add_album = %d", code)
	}
	batch(fmt.Sprintf(`{"action":"remove_album","album_id":%q,"ids":[%q]}`, album, a))
	if got := ids(list(t, h, token, "album="+album)); !slices.Equal(got, []string{b}) {
		t.Errorf("after remove_album: %v", got)
	}

	if code := batch(fmt.Sprintf(`{"action":"add_tag","tag_id":"nope","ids":[%q]}`, a)); code != http.StatusNotFound {
		t.Errorf("an unknown tag = %d, want 404", code)
	}
	if code := batch(fmt.Sprintf(`{"action":"add_tag","ids":[%q]}`, a)); code != http.StatusBadRequest {
		t.Errorf("add_tag without tag_id = %d, want 400", code)
	}
}

// uploadWith sends a file and an album_id, in the order asked for.
func uploadWith(t *testing.T, h http.Handler, token, albumID string, content []byte, albumFirst bool) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	field := func() { w.WriteField("album_id", albumID) }
	if albumFirst {
		field()
	}
	part, _ := w.CreateFormFile("file", "a.png")
	part.Write(content)
	if !albumFirst {
		field()
	}
	w.Close()
	req := httptest.NewRequest("POST", "/api/v1/media", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestUploadWithAnAlbumAttachesTheFileEvenWhenItIsADuplicate(t *testing.T) {
	h, token, _ := configuredEnv(t)
	album := create(t, h, token, "/api/v1/albums", `{"name":"A"}`)
	other := create(t, h, token, "/api/v1/albums", `{"name":"B"}`)

	for i, albumFirst := range []bool{true, false} { // the field may come before or after the file
		rec := uploadWith(t, h, token, album, pngFile(i), albumFirst)
		if rec.Code != http.StatusCreated {
			t.Fatalf("upload %d = %d %s", i, rec.Code, rec.Body)
		}
	}
	if got := ids(list(t, h, token, "album="+album)); len(got) != 2 {
		t.Fatalf("album = %v, want both files", got)
	}

	// The same content again, for another album: a 409 that still attaches.
	rec := uploadWith(t, h, token, other, pngFile(0), true)
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate = %d %s", rec.Code, rec.Body)
	}
	if got := ids(list(t, h, token, "album="+other)); len(got) != 1 {
		t.Errorf("the duplicate was not attached to its album: %v", got)
	}
}

func TestUploadToAnUnknownAlbumStoresNothing(t *testing.T) {
	h, token, _ := configuredEnv(t)
	if rec := uploadWith(t, h, token, "nope", pngFile(1), true); rec.Code != http.StatusNotFound {
		t.Fatalf("upload = %d %s, want 404", rec.Code, rec.Body)
	}
	if got := ids(list(t, h, token, "")); len(got) != 0 {
		t.Errorf("a file was stored for an album that does not exist: %v", got)
	}
}

func TestTagAndAlbumRoutesNeedASession(t *testing.T) {
	h, _, _ := configuredEnv(t)
	for _, r := range []struct{ method, path string }{
		{"GET", "/api/v1/tags"}, {"POST", "/api/v1/tags"}, {"PATCH", "/api/v1/tags/x"}, {"DELETE", "/api/v1/tags/x"},
		{"GET", "/api/v1/albums"}, {"POST", "/api/v1/albums"}, {"PATCH", "/api/v1/albums/x"}, {"DELETE", "/api/v1/albums/x"},
		{"POST", "/api/v1/albums/x/media"}, {"DELETE", "/api/v1/albums/x/media"},
	} {
		if code, _ := send(t, h, r.method, r.path, "", ""); code != http.StatusUnauthorized {
			t.Errorf("%s %s without a token = %d, want 401", r.method, r.path, code)
		}
	}
}
