package httpapi

import (
	"net/http"
	"testing"
)

func TestSettingsAreReadAndChangedByTheAdministrator(t *testing.T) {
	h, token, _ := configuredEnv(t)
	code, body := send(t, h, "GET", "/api/v1/settings", token, "")
	if code != http.StatusOK || body != `{"trash_days":30,"max_upload_bytes":4294967296}`+"\n" {
		t.Fatalf("GET = %d %s", code, body)
	}

	code, body = send(t, h, "PUT", "/api/v1/settings", token, `{"trash_days":7,"max_upload_bytes":1048576}`)
	if code != http.StatusOK || body != `{"trash_days":7,"max_upload_bytes":1048576}`+"\n" {
		t.Fatalf("PUT = %d %s", code, body)
	}
	if _, body = send(t, h, "GET", "/api/v1/settings", token, ""); body != `{"trash_days":7,"max_upload_bytes":1048576}`+"\n" {
		t.Errorf("GET after PUT = %s", body)
	}
}

func TestSettingsRefuseWhatIsIncompleteOrSilly(t *testing.T) {
	h, token, _ := configuredEnv(t)
	for _, body := range []string{`{}`, `{"trash_days":7}`, `{"trash_days":0,"max_upload_bytes":1}`, `{"trash_days":7,"max_upload_bytes":-1}`, `nope`} {
		if code, _ := send(t, h, "PUT", "/api/v1/settings", token, body); code != http.StatusBadRequest {
			t.Errorf("PUT %s = %d, want 400", body, code)
		}
	}
}

func TestSettingsAreForAdministrators(t *testing.T) {
	h, token, db := configuredEnv(t)
	if _, err := db.Exec(`UPDATE users SET is_admin = 0`); err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{"GET", "PUT"} {
		rec := call(t, h, method, "/api/v1/settings", token, `{"trash_days":7,"max_upload_bytes":1}`)
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s = %d, want 403", method, rec.Code)
		}
	}
	if code, _ := send(t, h, "GET", "/api/v1/settings", "", ""); code != http.StatusUnauthorized {
		t.Errorf("without a token = %d, want 401", code)
	}
}
