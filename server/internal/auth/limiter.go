package auth

import (
	"fmt"
	"sync"
	"time"
)

const (
	maxDelay    = 15 * time.Minute
	forgetAfter = time.Hour // a key quiet for this long starts again from zero
	purgeAbove  = 10_000    // idle keys are dropped once the table grows past this
)

// RateLimitError says how long to wait before the next attempt.
type RateLimitError struct{ RetryAfter time.Duration }

func (e *RateLimitError) Error() string {
	return fmt.Sprintf("too many attempts, retry in %s", e.RetryAfter.Round(time.Second))
}

// limiter slows down repeated failures per key. The first `free` failures
// cost nothing (typos); each further one doubles the wait, from 1 s to
// maxDelay. State is in memory: a restart gives an attacker a fresh start,
// but it also needs the server to be restarted, which only its owner can do.
type limiter struct {
	free int
	now  func() time.Time

	mu      sync.Mutex
	entries map[string]*failures
}

type failures struct {
	count int
	last  time.Time
}

func newLimiter(free int, now func() time.Time) *limiter {
	return &limiter{free: free, now: now, entries: map[string]*failures{}}
}

// wait returns how long the key must still wait, or 0 if it may try.
func (l *limiter) wait(key string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	f := l.live(key)
	if f == nil || f.count < l.free {
		return 0
	}
	// The exponent is capped well before a shift could overflow.
	delay := min(time.Second<<min(f.count-l.free, 20), maxDelay)
	return max(f.last.Add(delay).Sub(l.now()), 0)
}

func (l *limiter) fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	f := l.live(key)
	if f == nil {
		f = &failures{}
		l.entries[key] = f
	}
	f.count++
	f.last = l.now()
	if len(l.entries) > purgeAbove {
		for k := range l.entries {
			l.live(k)
		}
	}
}

func (l *limiter) reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.entries, key)
}

// live returns the key's record, dropping it first if it went quiet. The
// caller holds l.mu.
func (l *limiter) live(key string) *failures {
	f := l.entries[key]
	if f != nil && l.now().Sub(f.last) > forgetAfter {
		delete(l.entries, key)
		return nil
	}
	return f
}
