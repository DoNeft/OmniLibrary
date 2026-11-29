package auth

import (
	"testing"
	"time"
)

func newTestLimiter(free int) (*limiter, *time.Time) {
	clock := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	return newLimiter(free, func() time.Time { return clock }), &clock
}

func TestLimiterBlocksOnlyAfterTheFreeFailures(t *testing.T) {
	l, _ := newTestLimiter(3)
	for i := 1; i <= 2; i++ {
		l.fail("k")
		if d := l.wait("k"); d != 0 {
			t.Fatalf("blocked for %v after %d failures, want free", d, i)
		}
	}
	l.fail("k")
	if d := l.wait("k"); d != time.Second {
		t.Fatalf("wait after the 3rd failure = %v, want 1s", d)
	}
}

func TestLimiterDelayDoublesThenCaps(t *testing.T) {
	l, clock := newTestLimiter(1)
	var got []time.Duration
	for i := 0; i < 20; i++ {
		l.fail("k")
		got = append(got, l.wait("k"))
		*clock = clock.Add(got[i]) // wait it out, then fail again
	}
	want := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second}
	for i, w := range want {
		if got[i] != w {
			t.Errorf("delay %d = %v, want %v", i, got[i], w)
		}
	}
	if last := got[len(got)-1]; last != maxDelay {
		t.Errorf("delay never settles at the cap: %v, want %v", last, maxDelay)
	}
}

func TestLimiterUnblocksWhenTheDelayHasPassed(t *testing.T) {
	l, clock := newTestLimiter(1)
	l.fail("k")
	*clock = clock.Add(999 * time.Millisecond)
	if l.wait("k") == 0 {
		t.Error("unblocked too early")
	}
	*clock = clock.Add(time.Millisecond)
	if d := l.wait("k"); d != 0 {
		t.Errorf("still blocked for %v", d)
	}
}

func TestLimiterKeysAreIndependent(t *testing.T) {
	l, _ := newTestLimiter(1)
	l.fail("a")
	if l.wait("b") != 0 {
		t.Error("a failure of a blocked b")
	}
}

func TestLimiterResetForgetsTheFailures(t *testing.T) {
	l, _ := newTestLimiter(1)
	l.fail("k")
	l.reset("k")
	if l.wait("k") != 0 {
		t.Error("still blocked after reset")
	}
}

func TestLimiterForgetsAKeyAfterAnHourWithoutFailure(t *testing.T) {
	l, clock := newTestLimiter(2)
	l.fail("k")
	*clock = clock.Add(forgetAfter + time.Second)
	l.fail("k") // counts as the first failure again, not the second
	if d := l.wait("k"); d != 0 {
		t.Errorf("old failure still counted: blocked for %v", d)
	}
}

func TestLimiterDropsIdleKeysSoMemoryStaysBounded(t *testing.T) {
	l, clock := newTestLimiter(1)
	for i := 0; i < purgeAbove; i++ {
		l.fail(string(rune('a'+i%26)) + string(rune(i)))
	}
	*clock = clock.Add(forgetAfter + time.Second)
	l.fail("fresh")
	if n := len(l.entries); n > 2 {
		t.Errorf("%d entries kept after they all went idle", n)
	}
}
