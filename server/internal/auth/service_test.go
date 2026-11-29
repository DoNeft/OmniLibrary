package auth

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DoNeft/OmniLibrary/server/internal/store"
)

const goodPassword = "correct horse battery"

// newTestService opens a fresh database. The close is registered after
// t.TempDir, so it runs first: Windows cannot remove an open database.
func newTestService(t *testing.T) (*Service, *sql.DB) {
	t.Helper()
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	svc, err := New(db)
	if err != nil {
		t.Fatal(err)
	}
	return svc, db
}

// newTestServiceWithUser is a service whose administrator "alice" exists, with
// a clock the test can move.
func newTestServiceWithUser(t *testing.T) (*Service, *sql.DB, *time.Time) {
	t.Helper()
	svc, db := newTestService(t)
	if err := svc.Setup("1.2.3.4", svc.SetupCode(), "alice", goodPassword); err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return clock }
	return svc, db, &clock
}

func TestSetupCreatesTheAdministratorOnce(t *testing.T) {
	svc, _ := newTestService(t)
	if !svc.SetupRequired() {
		t.Fatal("a fresh server must require setup")
	}
	code := svc.SetupCode()
	if code == "" {
		t.Fatal("a fresh server must have a setup code")
	}

	if err := svc.Setup("1.2.3.4", code, "alice", goodPassword); err != nil {
		t.Fatalf("first setup: %v", err)
	}
	if svc.SetupRequired() {
		t.Error("setup still required after use")
	}
	if svc.SetupCode() != "" {
		t.Error("the setup code survived its use")
	}
	if err := svc.Setup("1.2.3.4", code, "bob", goodPassword); !errors.Is(err, ErrSetupDone) {
		t.Errorf("second setup = %v, want ErrSetupDone", err)
	}
}

func TestSetupAcceptsTheCodeHowEverItIsTyped(t *testing.T) {
	svc, _ := newTestService(t)
	typed := strings.ToLower(strings.ReplaceAll(svc.SetupCode(), "-", " "))
	if err := svc.Setup("1.2.3.4", " "+typed+" ", "alice", goodPassword); err != nil {
		t.Fatalf("setup with %q: %v", typed, err)
	}
}

func TestSetupRefusesAWrongCode(t *testing.T) {
	svc, _ := newTestService(t)
	err := svc.Setup("1.2.3.4", "AAAA-AAAA-AAAA", "alice", goodPassword)
	if !errors.Is(err, ErrInvalidSetupCode) {
		t.Fatalf("setup = %v, want ErrInvalidSetupCode", err)
	}
	if !svc.SetupRequired() {
		t.Error("a wrong code must not end the setup phase")
	}
}

func TestSetupRefusesBadInputWithoutConsumingTheCode(t *testing.T) {
	svc, _ := newTestService(t)
	code := svc.SetupCode()

	tests := []struct {
		name, user, password string
	}{
		{"empty name", "", goodPassword},
		{"blank name", "   ", goodPassword},
		{"name too long", strings.Repeat("a", 65), goodPassword},
		{"password too short", "alice", "short"},
		{"password too long", "alice", strings.Repeat("a", 1025)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := svc.Setup("1.2.3.4", code, tt.user, tt.password)
			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("setup = %v, want ErrInvalidInput", err)
			}
		})
	}
	if err := svc.Setup("1.2.3.4", code, "alice", goodPassword); err != nil {
		t.Fatalf("the code did not survive the bad attempts: %v", err)
	}
}

func TestSetupStoresAnArgon2idHashAndMarksTheUserAdmin(t *testing.T) {
	svc, db := newTestService(t)
	if err := svc.Setup("1.2.3.4", svc.SetupCode(), "alice", goodPassword); err != nil {
		t.Fatal(err)
	}
	var hash string
	var admin bool
	if err := db.QueryRow(`SELECT password_hash, is_admin FROM users WHERE name = 'alice'`).Scan(&hash, &admin); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$") || strings.Contains(hash, goodPassword) {
		t.Errorf("stored hash = %q", hash)
	}
	if !admin {
		t.Error("the first user must be the administrator")
	}
}

func TestNoSetupCodeOnceAnAdministratorExists(t *testing.T) {
	svc, db := newTestService(t)
	if err := svc.Setup("1.2.3.4", svc.SetupCode(), "alice", goodPassword); err != nil {
		t.Fatal(err)
	}

	restarted, err := New(db)
	if err != nil {
		t.Fatal(err)
	}
	if restarted.SetupRequired() || restarted.SetupCode() != "" {
		t.Error("a restart must not reopen the setup")
	}
}

func TestConcurrentSetupsCreateExactlyOneAdministrator(t *testing.T) {
	svc, db := newTestService(t)
	code := svc.SetupCode()

	var wg sync.WaitGroup
	var succeeded atomic.Int32
	for _, name := range []string{"a", "b", "c", "d", "e"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if svc.Setup("1.2.3.4", code, name, goodPassword) == nil {
				succeeded.Add(1)
			}
		}()
	}
	wg.Wait()

	var users int
	db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&users)
	if succeeded.Load() != 1 || users != 1 {
		t.Fatalf("succeeded = %d, users = %d, want 1 and 1", succeeded.Load(), users)
	}
}

func TestLoginOpensASessionForTheDevice(t *testing.T) {
	svc, _, _ := newTestServiceWithUser(t)

	token, sess, err := svc.Login("1.2.3.4", "alice", goodPassword, "Galaxy S26")
	if err != nil {
		t.Fatal(err)
	}
	if len(token) < 43 { // 256 bits in base64
		t.Errorf("token %q is too short", token)
	}
	got, err := svc.Authenticate(token)
	if err != nil {
		t.Fatalf("authenticate: %v", err)
	}
	if got.ID != sess.ID || got.DeviceName != "Galaxy S26" {
		t.Errorf("session = %+v, want id %s on Galaxy S26", got, sess.ID)
	}
}

func TestLoginIgnoresCaseOfTheName(t *testing.T) {
	svc, _, _ := newTestServiceWithUser(t)
	if _, _, err := svc.Login("1.2.3.4", "ALICE", goodPassword, "pc"); err != nil {
		t.Fatalf("login: %v", err)
	}
}

func TestTokenIsStoredHashedNeverInClear(t *testing.T) {
	svc, db, _ := newTestServiceWithUser(t)
	token, _, err := svc.Login("1.2.3.4", "alice", goodPassword, "pc")
	if err != nil {
		t.Fatal(err)
	}

	var stored string
	if err := db.QueryRow(`SELECT token_hash FROM sessions`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(token))
	if stored == token || stored != hex.EncodeToString(sum[:]) {
		t.Errorf("stored token_hash = %q, want the SHA-256 of the token", stored)
	}
}

func TestLoginFailsTheSameWayForWrongPasswordAndUnknownAccount(t *testing.T) {
	svc, _, _ := newTestServiceWithUser(t)
	for _, tt := range []struct{ name, user, password string }{
		{"wrong password", "alice", "not the password"},
		{"unknown account", "mallory", goodPassword},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := svc.Login("1.2.3.4", tt.user, tt.password, "pc")
			if err != ErrInvalidCredentials {
				t.Fatalf("login = %v, want ErrInvalidCredentials itself", err)
			}
		})
	}
}

func TestLoginBeforeSetupIsRefused(t *testing.T) {
	svc, _ := newTestService(t)
	if _, _, err := svc.Login("1.2.3.4", "alice", goodPassword, "pc"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("login = %v, want ErrInvalidCredentials", err)
	}
}

func TestLoginValidatesTheDeviceName(t *testing.T) {
	svc, _, _ := newTestServiceWithUser(t)
	if _, _, err := svc.Login("1.2.3.4", "alice", goodPassword, strings.Repeat("d", 65)); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("long device name: %v, want ErrInvalidInput", err)
	}
	_, sess, err := svc.Login("1.2.3.4", "alice", goodPassword, "  ")
	if err != nil {
		t.Fatal(err)
	}
	if sess.DeviceName == "" {
		t.Error("a blank device name must get a default label")
	}
}

func TestAuthenticateRefusesWhatIsNotAValidToken(t *testing.T) {
	svc, _, _ := newTestServiceWithUser(t)
	for _, token := range []string{"", "nope", strings.Repeat("A", 43)} {
		if _, err := svc.Authenticate(token); !errors.Is(err, ErrUnauthenticated) {
			t.Errorf("Authenticate(%q) = %v, want ErrUnauthenticated", token, err)
		}
	}
}

func TestSessionExpiresAfter30DaysWithoutUse(t *testing.T) {
	svc, _, clock := newTestServiceWithUser(t)
	token, _, _ := svc.Login("1.2.3.4", "alice", goodPassword, "pc")

	*clock = clock.Add(29 * 24 * time.Hour)
	if _, err := svc.Authenticate(token); err != nil {
		t.Fatalf("day 29: %v", err)
	}
	// Use at day 29 slides the expiry to day 59, so day 31 is still fine...
	*clock = clock.Add(2 * 24 * time.Hour)
	if _, err := svc.Authenticate(token); err != nil {
		t.Fatalf("day 31 after use at day 29: %v", err)
	}
	// ...but 30 days of silence end the session.
	*clock = clock.Add(30*24*time.Hour + time.Second)
	if _, err := svc.Authenticate(token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("after 30 idle days: %v, want ErrUnauthenticated", err)
	}
}

func TestRevokedSessionStopsWorkingAtOnce(t *testing.T) {
	svc, _, _ := newTestServiceWithUser(t)
	token, sess, _ := svc.Login("1.2.3.4", "alice", goodPassword, "pc")

	if err := svc.Revoke(sess.UserID, sess.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Authenticate(token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("revoked token: %v, want ErrUnauthenticated", err)
	}
	if err := svc.Revoke(sess.UserID, sess.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("second revoke = %v, want ErrNotFound", err)
	}
}

func TestCannotRevokeSomeoneElsesSession(t *testing.T) {
	svc, db, _ := newTestServiceWithUser(t)
	token, sess, _ := svc.Login("1.2.3.4", "alice", goodPassword, "pc")
	if _, err := db.Exec(`INSERT INTO users (id, name, password_hash, created_at) VALUES ('u2', 'bob', 'x', 0)`); err != nil {
		t.Fatal(err)
	}

	if err := svc.Revoke("u2", sess.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("revoke by another user = %v, want ErrNotFound", err)
	}
	if _, err := svc.Authenticate(token); err != nil {
		t.Errorf("the session died anyway: %v", err)
	}
}

func TestSessionsListsLiveDevicesNewestFirst(t *testing.T) {
	svc, _, clock := newTestServiceWithUser(t)
	_, first, _ := svc.Login("1.2.3.4", "alice", goodPassword, "pc")
	*clock = clock.Add(time.Minute)
	_, second, _ := svc.Login("1.2.3.4", "alice", goodPassword, "phone")
	*clock = clock.Add(time.Minute)
	_, gone, _ := svc.Login("1.2.3.4", "alice", goodPassword, "old tablet")
	if err := svc.Revoke(gone.UserID, gone.ID); err != nil {
		t.Fatal(err)
	}

	list, err := svc.Sessions(first.UserID)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].ID != second.ID || list[1].ID != first.ID {
		t.Fatalf("sessions = %+v, want [phone, pc]", list)
	}
}

// failLogins makes n failed attempts from ip on the given account name.
func failLogins(svc *Service, ip, name string, n int) {
	for i := 0; i < n; i++ {
		svc.Login(ip, name, "wrong password!", "pc")
	}
}

func TestBruteForceOnOneAccountIsBlockedEvenWithTheRightPassword(t *testing.T) {
	svc, _, clock := newTestServiceWithUser(t)
	failLogins(svc, "1.2.3.4", "alice", accountFree)

	var limited *RateLimitError
	_, _, err := svc.Login("1.2.3.4", "alice", goodPassword, "pc")
	if !errors.As(err, &limited) || limited.RetryAfter <= 0 {
		t.Fatalf("login = %v, want a RateLimitError with a delay", err)
	}

	*clock = clock.Add(limited.RetryAfter)
	if _, _, err := svc.Login("1.2.3.4", "alice", goodPassword, "pc"); err != nil {
		t.Fatalf("after waiting: %v", err)
	}
}

func TestChangingIPDoesNotEscapeTheAccountLimit(t *testing.T) {
	svc, _, _ := newTestServiceWithUser(t)
	failLogins(svc, "1.2.3.4", "alice", accountFree)

	var limited *RateLimitError
	if _, _, err := svc.Login("5.6.7.8", "alice", goodPassword, "pc"); !errors.As(err, &limited) {
		t.Fatalf("login from another IP = %v, want a RateLimitError", err)
	}
}

func TestChangingAccountNameDoesNotEscapeTheIPLimit(t *testing.T) {
	svc, _, _ := newTestServiceWithUser(t)
	for i := 0; i < ipFree; i++ {
		svc.Login("1.2.3.4", "guess"+string(rune('a'+i)), "wrong password!", "pc")
	}

	var limited *RateLimitError
	if _, _, err := svc.Login("1.2.3.4", "alice", goodPassword, "pc"); !errors.As(err, &limited) {
		t.Fatalf("login = %v, want a RateLimitError", err)
	}
	if _, _, err := svc.Login("5.6.7.8", "alice", goodPassword, "pc"); err != nil {
		t.Errorf("another IP must stay free: %v", err)
	}
}

func TestUnknownAccountsAreThrottledLikeRealOnes(t *testing.T) {
	svc, _, _ := newTestServiceWithUser(t)
	failLogins(svc, "1.2.3.4", "mallory", accountFree)

	var limited *RateLimitError
	if _, _, err := svc.Login("1.2.3.4", "mallory", "x", "pc"); !errors.As(err, &limited) {
		t.Fatalf("login = %v, want a RateLimitError", err)
	}
}

func TestSuccessfulLoginClearsTheAccountFailures(t *testing.T) {
	svc, _, _ := newTestServiceWithUser(t)
	failLogins(svc, "1.2.3.4", "alice", accountFree-1)
	if _, _, err := svc.Login("1.2.3.4", "alice", goodPassword, "pc"); err != nil {
		t.Fatal(err)
	}
	failLogins(svc, "1.2.3.4", "alice", accountFree-1)
	if _, _, err := svc.Login("1.2.3.4", "alice", goodPassword, "pc"); err != nil {
		t.Fatalf("typos spread over two visits must not lock the account: %v", err)
	}
}

func TestSetupCodeGuessingIsThrottledPerIP(t *testing.T) {
	svc, _ := newTestService(t)
	for i := 0; i < ipFree; i++ {
		svc.Setup("1.2.3.4", "AAAA-AAAA-AAAA", "alice", goodPassword)
	}

	var limited *RateLimitError
	if err := svc.Setup("1.2.3.4", svc.SetupCode(), "alice", goodPassword); !errors.As(err, &limited) {
		t.Fatalf("setup = %v, want a RateLimitError", err)
	}
	if err := svc.Setup("5.6.7.8", svc.SetupCode(), "alice", goodPassword); err != nil {
		t.Errorf("another IP must stay free: %v", err)
	}
}

func TestAConcurrentBurstOfGuessesIsStillLimited(t *testing.T) {
	svc, _, _ := newTestServiceWithUser(t)

	var wg sync.WaitGroup
	var verified atomic.Int32 // attempts that reached the password check
	for i := 0; i < 40; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, err := svc.Login("1.2.3.4", "alice", "wrong password!", "pc")
			if err == ErrInvalidCredentials {
				verified.Add(1)
			}
		}()
	}
	wg.Wait()

	if got := verified.Load(); got != accountFree {
		t.Fatalf("%d guesses of a burst of 40 were checked, want exactly %d", got, accountFree)
	}
}
