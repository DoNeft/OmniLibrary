package auth

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
)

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
