package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	// ErrInvalidCredentials is the only login failure: it must not say whether
	// the account exists.
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrUnauthenticated    = errors.New("not authenticated")
	ErrNotFound           = errors.New("not found")
)

const (
	sessionIdle      = 30 * 24 * time.Hour // sliding: every use pushes the end back
	slideAfter       = time.Hour           // avoids a write on every request
	maxDeviceNameLen = 64
	defaultDevice    = "Unknown device"
)

// Session is one signed-in device.
type Session struct {
	ID         string
	UserID     string
	DeviceName string
	CreatedAt  time.Time
	LastSeenAt time.Time
	ExpiresAt  time.Time
	IsAdmin    bool // set by Authenticate only
}

// Login checks the password and opens a session for this device. The token
// is returned once; only its hash is stored.
func (s *Service) Login(ip, name, password, device string) (string, Session, error) {
	device = strings.TrimSpace(device)
	if device == "" {
		device = defaultDevice
	}
	if utf8.RuneCountInString(device) > maxDeviceNameLen {
		return "", Session{}, ErrInvalidInput
	}
	userID, err := s.checkCredentials(ip, name, password)
	if err != nil {
		return "", Session{}, err
	}

	token, err := newToken()
	if err != nil {
		return "", Session{}, err
	}
	id, err := newID()
	if err != nil {
		return "", Session{}, err
	}
	now := s.now()
	sess := Session{ID: id, UserID: userID, DeviceName: device, CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(sessionIdle)}
	_, err = s.db.Exec(`INSERT INTO sessions (id, user_id, token_hash, device_name, created_at, last_seen_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		sess.ID, userID, hashToken(token), device, now.Unix(), now.Unix(), sess.ExpiresAt.Unix())
	if err != nil {
		return "", Session{}, fmt.Errorf("create session: %w", err)
	}
	return token, sess, nil
}

// checkCredentials returns the id of the account the password opens. The
// whole check runs under one lock, so that a burst of simultaneous guesses is
// counted one by one instead of all passing the throttle before the first
// failure is recorded. Throttled attempts return at once without hashing, so
// an attacker who is blocked does not hold the lock for long.
func (s *Service) checkCredentials(ip, name, password string) (string, error) {
	s.guard.Lock()
	defer s.guard.Unlock()

	name = strings.TrimSpace(name)
	ipKey, nameKey := "login:"+ip, strings.ToLower(name)
	if err := blocked(s.byIP.wait(ipKey), s.byName.wait(nameKey)); err != nil {
		return "", err
	}

	var userID, hash string
	err := s.db.QueryRow(`SELECT id, password_hash FROM users WHERE name = ?`, name).Scan(&userID, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		hash = s.dummyHash // same work as for a real account, so timing does not reveal it
	} else if err != nil {
		return "", fmt.Errorf("find user: %w", err)
	}
	if !verifyPassword(hash, password) || userID == "" {
		s.byIP.fail(ipKey)
		s.byName.fail(nameKey)
		return "", ErrInvalidCredentials
	}
	s.byName.reset(nameKey) // not the IP: someone with an account of their own could else wipe their record
	return userID, nil
}

// Authenticate resolves a bearer token to its live session.
func (s *Service) Authenticate(token string) (Session, error) {
	now := s.now()
	var admin bool
	sess, err := scanSession(s.db.QueryRow(`SELECT s.id, s.user_id, s.device_name, s.created_at, s.last_seen_at, s.expires_at, u.is_admin
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ? AND s.revoked_at IS NULL AND s.expires_at > ?`,
		hashToken(token), now.Unix()), &admin)
	sess.IsAdmin = admin
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, ErrUnauthenticated
	}
	if err != nil {
		return Session{}, fmt.Errorf("find session: %w", err)
	}

	if now.Sub(sess.LastSeenAt) >= slideAfter {
		sess.LastSeenAt, sess.ExpiresAt = now, now.Add(sessionIdle)
		_, err := s.db.Exec(`UPDATE sessions SET last_seen_at = ?, expires_at = ? WHERE id = ?`,
			sess.LastSeenAt.Unix(), sess.ExpiresAt.Unix(), sess.ID)
		if err != nil {
			return Session{}, fmt.Errorf("renew session: %w", err)
		}
	}
	return sess, nil
}

// Sessions lists the live devices of a user, newest first.
func (s *Service) Sessions(userID string) ([]Session, error) {
	rows, err := s.db.Query(`SELECT id, user_id, device_name, created_at, last_seen_at, expires_at
		FROM sessions WHERE user_id = ? AND revoked_at IS NULL AND expires_at > ?
		ORDER BY created_at DESC, rowid DESC`, userID, s.now().Unix())
	if err != nil {
		return nil, fmt.Errorf("list sessions: %w", err)
	}
	defer rows.Close()

	var list []Session
	for rows.Next() {
		sess, err := scanSession(rows)
		if err != nil {
			return nil, fmt.Errorf("read session: %w", err)
		}
		list = append(list, sess)
	}
	return list, rows.Err()
}

// Revoke ends one of the user's sessions. A session of another user is
// reported as not found, so ids cannot be probed.
func (s *Service) Revoke(userID, sessionID string) error {
	res, err := s.db.Exec(`UPDATE sessions SET revoked_at = ? WHERE id = ? AND user_id = ? AND revoked_at IS NULL`,
		s.now().Unix(), sessionID, userID)
	if err != nil {
		return fmt.Errorf("revoke session: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

type rowScanner interface{ Scan(dest ...any) error }

// scanSession reads the columns of a session, then any extra columns the
// query adds after them.
func scanSession(r rowScanner, extra ...any) (Session, error) {
	var sess Session
	var created, seen, expires int64
	dest := append([]any{&sess.ID, &sess.UserID, &sess.DeviceName, &created, &seen, &expires}, extra...)
	if err := r.Scan(dest...); err != nil {
		return Session{}, err
	}
	sess.CreatedAt, sess.LastSeenAt, sess.ExpiresAt = time.Unix(created, 0), time.Unix(seen, 0), time.Unix(expires, 0)
	return sess, nil
}

// newToken returns 256 random bits, URL-safe.
func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("random token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// hashToken is a plain SHA-256: the token is already 256 random bits, so a
// slow hash would add cost without adding safety.
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
