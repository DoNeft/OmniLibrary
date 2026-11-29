package auth

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"
)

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

func TestSessionKnowsIfTheUserIsAnAdministrator(t *testing.T) {
	svc, db, _ := newTestServiceWithUser(t)
	token, _, err := svc.Login("1.2.3.4", "alice", goodPassword, "pc")
	if err != nil {
		t.Fatal(err)
	}
	sess, err := svc.Authenticate(token)
	if err != nil || !sess.IsAdmin {
		t.Fatalf("the account created by setup: IsAdmin = %v, err = %v", sess.IsAdmin, err)
	}

	if _, err := db.Exec(`UPDATE users SET is_admin = 0`); err != nil {
		t.Fatal(err)
	}
	if sess, _ := svc.Authenticate(token); sess.IsAdmin {
		t.Error("a user who is not an administrator is reported as one")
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
