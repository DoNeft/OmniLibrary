package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

var (
	ErrSetupDone        = errors.New("setup already done")
	ErrInvalidSetupCode = errors.New("invalid setup code")
	ErrInvalidInput     = errors.New("invalid input")
)

const (
	maxNameLen     = 64
	minPasswordLen = 10
	maxPasswordLen = 1024 // argon2 on a huge input would be a cheap way to burn CPU

	// No 0/O or 1/I: the code is read from a console and typed by hand.
	codeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	codeLen      = 12
)

// Service owns the accounts and sessions of the server.
type Service struct {
	db  *sql.DB
	now func() time.Time

	// dummyHash is checked when the account does not exist, so that an
	// unknown name costs as much time as a wrong password.
	dummyHash string

	mu        sync.Mutex
	setupCode string // empty once an administrator exists
}

// New prepares the service. On a server without any account it also creates
// the one-time setup code; the caller shows it to the owner (see SetupCode).
func New(db *sql.DB) (*Service, error) {
	dummy, err := hashPassword("no such account")
	if err != nil {
		return nil, err
	}
	s := &Service{db: db, now: time.Now, dummyHash: dummy}
	var users int
	if err := db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&users); err != nil {
		return nil, fmt.Errorf("count users: %w", err)
	}
	if users == 0 {
		code, err := newSetupCode()
		if err != nil {
			return nil, err
		}
		s.setupCode = code
	}
	return s, nil
}

// SetupRequired reports whether the server still waits for its first account.
func (s *Service) SetupRequired() bool { return s.SetupCode() != "" }

// SetupCode returns the pending setup code, or "" once the setup is done.
func (s *Service) SetupCode() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.setupCode
}

// Setup creates the administrator. It works once: the code is spent as soon
// as the account exists.
func (s *Service) Setup(ip, code, name, password string) error {
	expected := s.SetupCode()
	if expected == "" {
		return ErrSetupDone
	}
	if subtle.ConstantTimeCompare([]byte(normalizeCode(code)), []byte(normalizeCode(expected))) != 1 {
		return ErrInvalidSetupCode
	}
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > maxNameLen || len(password) < minPasswordLen || len(password) > maxPasswordLen {
		return ErrInvalidInput
	}
	hash, err := hashPassword(password)
	if err != nil {
		return err
	}
	id, err := newID()
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.setupCode == "" { // another request won while we were hashing
		return ErrSetupDone
	}
	res, err := s.db.Exec(`INSERT INTO users (id, name, password_hash, is_admin, created_at)
		SELECT ?, ?, ?, 1, ? WHERE NOT EXISTS (SELECT 1 FROM users)`,
		id, name, hash, s.now().Unix())
	if err != nil {
		return fmt.Errorf("create administrator: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrSetupDone
	}
	s.setupCode = ""
	return nil
}

// newSetupCode returns 12 characters grouped by four, such as 7KQ2-M9XD-4HTB.
func newSetupCode() (string, error) {
	b := make([]byte, codeLen)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("random setup code: %w", err)
	}
	var sb strings.Builder
	for i, v := range b {
		if i > 0 && i%4 == 0 {
			sb.WriteByte('-')
		}
		sb.WriteByte(codeAlphabet[int(v)%len(codeAlphabet)]) // 256 is a multiple of 32: no bias
	}
	return sb.String(), nil
}

func normalizeCode(code string) string {
	return strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(strings.TrimSpace(code)))
}

// newID returns a random 128-bit identifier in hexadecimal.
func newID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("random id: %w", err)
	}
	return hex.EncodeToString(b), nil
}
