package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

const password = "correct horse battery"

// call sends one request. token and body are optional.
func call(t *testing.T, h http.Handler, method, path, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decode(t *testing.T, rec *httptest.ResponseRecorder, into any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), into); err != nil {
		t.Fatalf("body %q is not the expected JSON: %v", rec.Body.String(), err)
	}
}

// errorCode returns error.code of a response, failing if it is not an error body.
func errorCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Error struct{ Code, Message string }
	}
	decode(t, rec, &body)
	if body.Error.Code == "" || body.Error.Message == "" {
		t.Fatalf("not an error body: %s", rec.Body.String())
	}
	return body.Error.Code
}

func setupBody(code string) string {
	b, _ := json.Marshal(map[string]string{"code": code, "name": "alice", "password": password})
	return string(b)
}

// newConfiguredHandler is a server whose administrator alice already exists.
func newConfiguredHandler(t *testing.T) http.Handler {
	t.Helper()
	h, svc := newTestHandler(t)
	if rec := call(t, h, "POST", "/api/v1/setup", "", setupBody(svc.SetupCode())); rec.Code != http.StatusCreated {
		t.Fatalf("setup: %d %s", rec.Code, rec.Body)
	}
	return h
}

// login opens a session for a new device and returns its token and id.
func login(t *testing.T, h http.Handler, device string) (token, sessionID string) {
	t.Helper()
	body := `{"name":"alice","password":"` + password + `","device_name":"` + device + `"}`
	rec := call(t, h, "POST", "/api/v1/auth/login", "", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("login: %d %s", rec.Code, rec.Body)
	}
	var out struct {
		Token   string
		Session struct{ ID string }
	}
	decode(t, rec, &out)
	return out.Token, out.Session.ID
}

func TestSetupOverHTTPWorksOnceThenIsDead(t *testing.T) {
	h, svc := newTestHandler(t)
	code := svc.SetupCode()

	var info struct {
		SetupRequired bool `json:"setup_required"`
	}
	decode(t, call(t, h, "GET", "/api/v1/info", "", ""), &info)
	if !info.SetupRequired {
		t.Fatal("info must announce the pending setup")
	}

	if rec := call(t, h, "POST", "/api/v1/setup", "", setupBody(code)); rec.Code != http.StatusCreated {
		t.Fatalf("setup = %d %s, want 201", rec.Code, rec.Body)
	}
	decode(t, call(t, h, "GET", "/api/v1/info", "", ""), &info)
	if info.SetupRequired {
		t.Error("info still announces a setup after it was used")
	}

	rec := call(t, h, "POST", "/api/v1/setup", "", setupBody(code))
	if rec.Code != http.StatusConflict || errorCode(t, rec) != "setup_done" {
		t.Fatalf("second setup = %d %s, want 409 setup_done", rec.Code, rec.Body)
	}
}

func TestSetupErrors(t *testing.T) {
	h, svc := newTestHandler(t)
	tests := []struct {
		name, body, code string
		status           int
	}{
		{"wrong code", setupBody("AAAA-AAAA-AAAA"), "invalid_setup_code", http.StatusForbidden},
		{"short password", `{"code":"` + svc.SetupCode() + `","name":"alice","password":"short"}`, "invalid_request", http.StatusBadRequest},
		{"not JSON", `nope`, "invalid_request", http.StatusBadRequest},
		{"empty body", ``, "invalid_request", http.StatusBadRequest},
		{"oversized body", `{"name":"` + strings.Repeat("a", 100_000) + `"}`, "invalid_request", http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := call(t, h, "POST", "/api/v1/setup", "", tt.body)
			if rec.Code != tt.status || errorCode(t, rec) != tt.code {
				t.Fatalf("= %d %s, want %d %s", rec.Code, rec.Body, tt.status, tt.code)
			}
		})
	}
	// None of those burned the code.
	if rec := call(t, h, "POST", "/api/v1/setup", "", setupBody(svc.SetupCode())); rec.Code != http.StatusCreated {
		t.Fatalf("the real setup afterwards: %d %s", rec.Code, rec.Body)
	}
}

func TestLoginGivesATokenThatListsTheDevice(t *testing.T) {
	h := newConfiguredHandler(t)
	token, id := login(t, h, "Galaxy S26")

	rec := call(t, h, "GET", "/api/v1/auth/sessions", token, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("sessions = %d %s", rec.Code, rec.Body)
	}
	var list struct {
		Items []struct {
			ID         string
			DeviceName string `json:"device_name"`
			Current    bool
		}
		NextCursor *string `json:"next_cursor"`
	}
	decode(t, rec, &list)
	if len(list.Items) != 1 || list.Items[0].ID != id || list.Items[0].DeviceName != "Galaxy S26" || !list.Items[0].Current {
		t.Errorf("items = %+v, want the current Galaxy S26 session %s", list.Items, id)
	}
	if list.NextCursor != nil {
		t.Errorf("next_cursor = %q, want null", *list.NextCursor)
	}
}

func TestBadLoginsAnswerIdentically(t *testing.T) {
	h := newConfiguredHandler(t)
	wrong := call(t, h, "POST", "/api/v1/auth/login", "", `{"name":"alice","password":"not the password"}`)
	unknown := call(t, h, "POST", "/api/v1/auth/login", "", `{"name":"mallory","password":"not the password"}`)

	if wrong.Code != http.StatusUnauthorized || errorCode(t, wrong) != "invalid_credentials" {
		t.Fatalf("wrong password = %d %s", wrong.Code, wrong.Body)
	}
	if unknown.Code != wrong.Code || unknown.Body.String() != wrong.Body.String() {
		t.Errorf("unknown account answers differently:\n%d %s\n%d %s", unknown.Code, unknown.Body, wrong.Code, wrong.Body)
	}
}

func TestRepeatedBadLoginsGet429WithRetryAfter(t *testing.T) {
	h := newConfiguredHandler(t)
	for i := 0; i < 5; i++ {
		call(t, h, "POST", "/api/v1/auth/login", "", `{"name":"alice","password":"not the password"}`)
	}
	rec := call(t, h, "POST", "/api/v1/auth/login", "", `{"name":"alice","password":"`+password+`"}`)

	if rec.Code != http.StatusTooManyRequests || errorCode(t, rec) != "too_many_attempts" {
		t.Fatalf("= %d %s, want 429 too_many_attempts", rec.Code, rec.Body)
	}
	if secs, err := strconv.Atoi(rec.Header().Get("Retry-After")); err != nil || secs < 1 {
		t.Errorf("Retry-After = %q, want a number of seconds", rec.Header().Get("Retry-After"))
	}
}

func TestEverythingButThePublicRoutesNeedsAToken(t *testing.T) {
	h := newConfiguredHandler(t)
	token, _ := login(t, h, "pc")

	protected := []struct{ method, path string }{
		{"POST", "/api/v1/auth/logout"},
		{"GET", "/api/v1/auth/sessions"},
		{"DELETE", "/api/v1/auth/sessions/abc"},
		// Routes that do not exist yet must be closed too: a route added later
		// without thinking about auth is then protected from its first day.
		{"GET", "/api/v1/media"},
		{"POST", "/api/v1/media"},
		{"GET", "/api/v1/media/abc/original"},
		{"DELETE", "/api/v1/anything/at/all"},
	}
	for _, r := range protected {
		t.Run(r.method+" "+r.path, func(t *testing.T) {
			rec := call(t, h, r.method, r.path, "", "")
			if rec.Code != http.StatusUnauthorized || errorCode(t, rec) != "unauthenticated" {
				t.Fatalf("without token = %d %s, want 401 unauthenticated", rec.Code, rec.Body)
			}
			if rec.Header().Get("WWW-Authenticate") == "" {
				t.Error("a 401 must say how to authenticate")
			}
		})
	}

	// With a token, the same unknown route is a plain 404, not a 401.
	if rec := call(t, h, "GET", "/api/v1/anything/at/all", token, ""); rec.Code != http.StatusNotFound {
		t.Errorf("authenticated unknown route = %d, want 404", rec.Code)
	}

	for _, r := range []struct{ method, path string }{
		{"GET", "/healthz"}, {"GET", "/api/v1/info"},
		{"POST", "/api/v1/setup"}, {"POST", "/api/v1/auth/login"},
	} {
		if rec := call(t, h, r.method, r.path, "", ""); rec.Code == http.StatusUnauthorized {
			t.Errorf("%s %s must stay public but answered 401", r.method, r.path)
		}
	}
}

func TestOnlyAWellFormedBearerHeaderAuthenticates(t *testing.T) {
	h := newConfiguredHandler(t)
	token, _ := login(t, h, "pc")

	tests := []struct {
		name, header, query string
		want                int
	}{
		{"bearer", "Bearer " + token, "", http.StatusOK},
		{"scheme is case-insensitive", "bearer " + token, "", http.StatusOK},
		{"other scheme", "Basic " + token, "", http.StatusUnauthorized},
		{"no scheme", token, "", http.StatusUnauthorized},
		{"empty token", "Bearer ", "", http.StatusUnauthorized},
		{"wrong token", "Bearer " + strings.Repeat("A", 43), "", http.StatusUnauthorized},
		{"token in the URL is ignored", "", "?token=" + token, http.StatusUnauthorized},
		{"access_token in the URL is ignored", "", "?access_token=" + token, http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/api/v1/auth/sessions"+tt.query, nil)
			if tt.header != "" {
				req.Header.Set("Authorization", tt.header)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tt.want {
				t.Errorf("= %d, want %d", rec.Code, tt.want)
			}
		})
	}
}

func TestLogoutKillsOnlyThisDevice(t *testing.T) {
	h := newConfiguredHandler(t)
	pc, _ := login(t, h, "pc")
	phone, _ := login(t, h, "phone")

	if rec := call(t, h, "POST", "/api/v1/auth/logout", pc, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("logout = %d %s", rec.Code, rec.Body)
	}
	if rec := call(t, h, "GET", "/api/v1/auth/sessions", pc, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("token after logout = %d, want 401", rec.Code)
	}
	if rec := call(t, h, "GET", "/api/v1/auth/sessions", phone, ""); rec.Code != http.StatusOK {
		t.Errorf("the other device = %d, want 200", rec.Code)
	}
}

func TestRevokingAnotherDeviceFromThisOne(t *testing.T) {
	h := newConfiguredHandler(t)
	pc, _ := login(t, h, "pc")
	phone, phoneID := login(t, h, "phone")

	if rec := call(t, h, "DELETE", "/api/v1/auth/sessions/"+phoneID, pc, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("revoke = %d %s", rec.Code, rec.Body)
	}
	if rec := call(t, h, "GET", "/api/v1/auth/sessions", phone, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("revoked device = %d, want 401", rec.Code)
	}
	rec := call(t, h, "DELETE", "/api/v1/auth/sessions/"+phoneID, pc, "")
	if rec.Code != http.StatusNotFound || errorCode(t, rec) != "not_found" {
		t.Errorf("revoking twice = %d %s, want 404 not_found", rec.Code, rec.Body)
	}
}

func TestResponsesAreNeverSniffedAsAnotherType(t *testing.T) {
	h := newConfiguredHandler(t)
	for _, rec := range []*httptest.ResponseRecorder{
		call(t, h, "GET", "/api/v1/info", "", ""),
		call(t, h, "GET", "/api/v1/auth/sessions", "", ""), // an error response
	} {
		if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("X-Content-Type-Options = %q, want nosniff", got)
		}
	}
}

func TestUnexpectedErrorsAreLoggedButNotSentToTheClient(t *testing.T) {
	var logs bytes.Buffer
	cause := errors.New("open /srv/omnilibrary/data/omnilibrary.db: permission denied")

	rec := httptest.NewRecorder()
	writeError(rec, slog.New(slog.NewTextHandler(&logs, nil)), cause)

	if rec.Code != http.StatusInternalServerError || errorCode(t, rec) != "internal" {
		t.Fatalf("= %d %s, want 500 internal", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "/srv") || strings.Contains(rec.Body.String(), "permission") {
		t.Errorf("the response leaks the cause: %s", rec.Body)
	}
	if !strings.Contains(logs.String(), "permission denied") {
		t.Errorf("the operator cannot see the cause: %q", logs.String())
	}
}
