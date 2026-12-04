package api

import (
	"strings"
	"sync"
	"time"
)

// Per-account login lockout (in addition to per-IP RateLimit on /api/login).
const (
	loginAccountMaxFails   = 5
	loginAccountLockWindow = 15 * time.Minute
)

// accountLockout tracks failed password attempts per username key.
type accountLockout struct {
	mu     sync.Mutex
	fails  map[string][]time.Time
	limit  int
	window time.Duration
}

func newAccountLockout(limit int, window time.Duration) *accountLockout {
	return &accountLockout{
		fails:  make(map[string][]time.Time),
		limit:  limit,
		window: window,
	}
}

func normalizeLoginKey(username string) string {
	return strings.ToLower(strings.TrimSpace(username))
}

func (l *accountLockout) pruneLocked(key string, now time.Time) []time.Time {
	cutoff := now.Add(-l.window)
	times := l.fails[key]
	kept := times[:0]
	for _, t := range times {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		delete(l.fails, key)
		return nil
	}
	l.fails[key] = kept
	return kept
}

// locked reports whether the account key is currently locked out.
func (l *accountLockout) locked(username string) bool {
	key := normalizeLoginKey(username)
	if key == "" {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	kept := l.pruneLocked(key, time.Now())
	return len(kept) >= l.limit
}

// recordFailure notes a failed password attempt for the username.
func (l *accountLockout) recordFailure(username string) {
	key := normalizeLoginKey(username)
	if key == "" {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	kept := l.pruneLocked(key, now)
	l.fails[key] = append(kept, now)

	// Bound map growth from unique guessed usernames.
	if len(l.fails) > 10_000 {
		cutoff := now.Add(-l.window)
		for k, v := range l.fails {
			if len(v) == 0 || !v[len(v)-1].After(cutoff) {
				delete(l.fails, k)
			}
		}
	}
}

// clearFailures resets the failure window after a successful password check.
func (l *accountLockout) clearFailures(username string) {
	key := normalizeLoginKey(username)
	if key == "" {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.fails, key)
}
