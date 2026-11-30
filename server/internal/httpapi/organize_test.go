package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func send(t *testing.T, h http.Handler, method, path, token, body string) (int, string) {
	t.Helper()
	rec := call(t, h, method, path, token, body)
	return rec.Code, rec.Body.String()
}

func ids(page listAnswer) []string {
	var out []string
	for _, it := range page.Items {
		out = append(out, it.ID)
	}
	return out
}

func TestFavoriteTrashAndRestoreOneMedia(t *testing.T) {
	h, token, _ := configuredEnv(t)
	id := uploadID(t, h, token, pngFile(1))
	path := "/api/v1/media/" + id

	code, body := send(t, h, "PATCH", path, token, `{"favorite": true}`)
	var v struct{ Favorite bool }
	json.Unmarshal([]byte(body), &v)
	if code != http.StatusOK || !v.Favorite {
		t.Fatalf("PATCH = %d %s", code, body)
	}

	for i := 0; i < 2; i++ { // trashing twice is not an error
		if code, body := send(t, h, "DELETE", path, token, ""); code != http.StatusNoContent {
			t.Fatalf("DELETE = %d %s", code, body)
		}
	}
	if got := ids(list(t, h, token, "")); len(got) != 0 {
		t.Fatalf("a trashed media is listed: %v", got)
	}
	if got := ids(list(t, h, token, "trash=true")); len(got) != 1 || got[0] != id {
		t.Fatalf("trash = %v", got)
	}
	if code, _ := send(t, h, "POST", path+"/restore", token, ""); code != http.StatusNoContent {
		t.Fatalf("restore = %d", code)
	}
	if got := ids(list(t, h, token, "")); len(got) != 1 {
		t.Fatalf("restored media not listed: %v", got)
	}
}

func TestOneMediaRoutesAnswer404ForAnUnknownMediaAndRefuseAnEmptyPatch(t *testing.T) {
	h, token, _ := configuredEnv(t)
	id := uploadID(t, h, token, pngFile(1))
	for _, r := range []struct{ method, path, body string }{
		{"PATCH", "/api/v1/media/nope", `{"favorite": true}`},
		{"DELETE", "/api/v1/media/nope", ""},
		{"POST", "/api/v1/media/nope/restore", ""},
	} {
		if code, _ := send(t, h, r.method, r.path, token, r.body); code != http.StatusNotFound {
			t.Errorf("%s %s = %d, want 404", r.method, r.path, code)
		}
	}
	if code, _ := send(t, h, "PATCH", "/api/v1/media/"+id, token, `{}`); code != http.StatusBadRequest {
		t.Errorf("PATCH without a field = %d, want 400", code)
	}
}

func TestBatchActions(t *testing.T) {
	h, token, _ := configuredEnv(t)
	a, b := uploadID(t, h, token, pngFile(1)), uploadID(t, h, token, pngFile(2))
	batch := func(action string, ids ...string) (int, string) {
		raw, _ := json.Marshal(map[string]any{"action": action, "ids": ids})
		return send(t, h, "POST", "/api/v1/media/batch", token, string(raw))
	}

	if code, body := batch("favorite", a, b, "unknown"); code != http.StatusNoContent {
		t.Fatalf("favorite = %d %s", code, body)
	}
	if got := ids(list(t, h, token, "favorite=true")); len(got) != 2 {
		t.Fatalf("favorites %v", got)
	}
	batch("unfavorite", a)
	if got := ids(list(t, h, token, "favorite=true")); len(got) != 1 || got[0] != b {
		t.Fatalf("favorites after unfavorite: %v", got)
	}
	batch("trash", a, b)
	if got := ids(list(t, h, token, "trash=true")); len(got) != 2 {
		t.Fatalf("trash %v", got)
	}
	batch("restore", a)
	if got := ids(list(t, h, token, "")); len(got) != 1 || got[0] != a {
		t.Fatalf("library after restore: %v", got)
	}

	if code, _ := batch("explode", a); code != http.StatusBadRequest {
		t.Errorf("unknown action = %d, want 400", code)
	}
	tooMany := make([]string, maxBatchIDs+1)
	if code, _ := batch("trash", tooMany...); code != http.StatusBadRequest {
		t.Errorf("%d ids = %d, want 400", len(tooMany), code)
	}
	if code, _ := send(t, h, "POST", "/api/v1/media/batch", token, `{"action":"trash"}`); code != http.StatusBadRequest {
		t.Errorf("no ids = %d, want 400", code)
	}
}

func TestAMediaInTheTrashIsReportedByExistsAndRestoredByAnUpload(t *testing.T) {
	h, token, _ := configuredEnv(t)
	id := uploadID(t, h, token, pngFile(1))
	send(t, h, "DELETE", "/api/v1/media/"+id, token, "")

	_, body := send(t, h, "POST", "/api/v1/media/exists", token, `{"hashes":["`+sha(pngFile(1))+`"]}`)
	if !strings.Contains(body, `"in_trash":true`) {
		t.Errorf("exists = %s, want in_trash", body)
	}
	rec := upload(t, h, token, "again.png", pngFile(1))
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"restored":true`) ||
		!strings.Contains(rec.Body.String(), id) {
		t.Fatalf("upload = %d %s, want a 409 naming %s as restored", rec.Code, rec.Body, id)
	}
	if got := ids(list(t, h, token, "")); len(got) != 1 || got[0] != id {
		t.Errorf("library = %v, want the restored media", got)
	}
	if rec := upload(t, h, token, "again.png", pngFile(1)); strings.Contains(rec.Body.String(), `"restored":true`) {
		t.Errorf("a second upload restored again: %s", rec.Body)
	}
}

func TestEmptyTheTrash(t *testing.T) {
	h, token, _ := configuredEnv(t)
	gone, kept := uploadID(t, h, token, pngFile(1)), uploadID(t, h, token, pngFile(2))
	send(t, h, "DELETE", "/api/v1/media/"+gone, token, "")

	code, body := send(t, h, "DELETE", "/api/v1/trash", token, "")
	if code != http.StatusOK || !strings.Contains(body, `"purged":1`) {
		t.Fatalf("DELETE /trash = %d %s", code, body)
	}
	if code, _ := send(t, h, "GET", "/api/v1/media/"+gone, token, ""); code != http.StatusNotFound {
		t.Errorf("purged media = %d, want 404", code)
	}
	if code, _ := send(t, h, "GET", "/api/v1/media/"+kept, token, ""); code != http.StatusOK {
		t.Errorf("kept media = %d, want 200", code)
	}
}

func TestOrganizeRoutesNeedASession(t *testing.T) {
	h, _, _ := configuredEnv(t)
	for _, r := range []struct{ method, path string }{
		{"PATCH", "/api/v1/media/x"}, {"DELETE", "/api/v1/media/x"}, {"POST", "/api/v1/media/x/restore"},
		{"POST", "/api/v1/media/batch"}, {"DELETE", "/api/v1/trash"},
	} {
		if code, _ := send(t, h, r.method, r.path, "", ""); code != http.StatusUnauthorized {
			t.Errorf("%s %s without a token = %d, want 401", r.method, r.path, code)
		}
	}
}
