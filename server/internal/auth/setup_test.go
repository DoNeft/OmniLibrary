package auth

import (
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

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
