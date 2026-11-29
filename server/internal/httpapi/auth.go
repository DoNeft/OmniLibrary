package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/DoNeft/OmniLibrary/server/internal/auth"
)

const maxBodyBytes = 8 << 10 // every body of this file is a few short fields

type sessionHandler func(w http.ResponseWriter, r *http.Request, sess auth.Session)

// private runs next only for a request carrying the bearer token of a live
// session. The token is read from the Authorization header and nowhere else:
// a token in a URL would end up in logs and browser history.
func (a *api) private(next sessionHandler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		token = strings.TrimSpace(token)
		if !strings.EqualFold(scheme, "Bearer") || token == "" {
			writeError(w, a.log, auth.ErrUnauthenticated)
			return
		}
		sess, err := a.auth.Authenticate(token)
		if err != nil {
			writeError(w, a.log, err)
			return
		}
		next(w, r, sess)
	})
}

func (a *api) setup(w http.ResponseWriter, r *http.Request) {
	var in struct{ Code, Name, Password string }
	if !readJSON(w, r, &in) {
		return
	}
	if err := a.auth.Setup(clientIP(r), in.Code, in.Name, in.Password); err != nil {
		writeError(w, a.log, err)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

func (a *api) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name       string
		Password   string
		DeviceName string `json:"device_name"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	token, sess, err := a.auth.Login(clientIP(r), in.Name, in.Password, in.DeviceName)
	if err != nil {
		writeError(w, a.log, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Token   string      `json:"token"`
		Session sessionView `json:"session"`
	}{token, newSessionView(sess, sess.ID)})
}

func (a *api) logout(w http.ResponseWriter, _ *http.Request, sess auth.Session) {
	a.revoke(w, sess.UserID, sess.ID)
}

func (a *api) revokeSession(w http.ResponseWriter, r *http.Request, sess auth.Session) {
	a.revoke(w, sess.UserID, r.PathValue("id"))
}

func (a *api) revoke(w http.ResponseWriter, userID, sessionID string) {
	if err := a.auth.Revoke(userID, sessionID); err != nil {
		writeError(w, a.log, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) listSessions(w http.ResponseWriter, _ *http.Request, sess auth.Session) {
	list, err := a.auth.Sessions(sess.UserID)
	if err != nil {
		writeError(w, a.log, err)
		return
	}
	items := make([]sessionView, 0, len(list)) // [] rather than null when empty
	for _, s := range list {
		items = append(items, newSessionView(s, sess.ID))
	}
	writeJSON(w, http.StatusOK, struct {
		Items      []sessionView `json:"items"`
		NextCursor *string       `json:"next_cursor"`
	}{Items: items})
}

type sessionView struct {
	ID         string    `json:"id"`
	DeviceName string    `json:"device_name"`
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
	ExpiresAt  time.Time `json:"expires_at"`
	Current    bool      `json:"current"`
}

func newSessionView(s auth.Session, currentID string) sessionView {
	return sessionView{s.ID, s.DeviceName, s.CreatedAt.UTC(), s.LastSeenAt.UTC(), s.ExpiresAt.UTC(), s.ID == currentID}
}

// readJSON decodes a short body into v, or answers 400 and returns false.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	return readJSONLimit(w, r, v, maxBodyBytes)
}

func readJSONLimit(w http.ResponseWriter, r *http.Request, v any, limit int64) bool {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid_request", "The request body is not valid.")
		return false
	}
	return true
}

// clientIP is the address of the TCP peer. Behind a reverse proxy every
// client shares the proxy's address, so the per-IP limit then acts as one
// limit for everybody; X-Forwarded-For is not trusted because anyone could
// forge it and escape the limit.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// writeError maps a service error to its HTTP answer. Anything unexpected is
// logged with its cause and shown to the client as a bare 500.
func writeError(w http.ResponseWriter, log *slog.Logger, err error) {
	var limited *auth.RateLimitError
	switch {
	case errors.As(err, &limited):
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(limited.RetryAfter.Seconds()))))
		writeProblem(w, http.StatusTooManyRequests, "too_many_attempts", "Too many attempts, try again later.")
	case errors.Is(err, auth.ErrInvalidInput):
		writeProblem(w, http.StatusBadRequest, "invalid_request", "The request is not valid.")
	case errors.Is(err, auth.ErrInvalidSetupCode):
		writeProblem(w, http.StatusForbidden, "invalid_setup_code", "The setup code is not valid.")
	case errors.Is(err, auth.ErrSetupDone):
		writeProblem(w, http.StatusConflict, "setup_done", "The server is already set up.")
	case errors.Is(err, auth.ErrInvalidCredentials):
		writeProblem(w, http.StatusUnauthorized, "invalid_credentials", "Wrong name or password.")
	case errors.Is(err, auth.ErrUnauthenticated):
		w.Header().Set("WWW-Authenticate", "Bearer")
		writeProblem(w, http.StatusUnauthorized, "unauthenticated", "Sign in first.")
	case errors.Is(err, auth.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "not_found", "Not found.")
	default:
		log.Error("request failed", "error", err)
		writeProblem(w, http.StatusInternalServerError, "internal", "Something went wrong on the server.")
	}
}

// writeProblem sends the error body of the API: { "error": { code, message } }.
func writeProblem(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}
