package session

import (
	"crypto/sha256"
	"sync"
	"time"

	"github.com/sunzinet/edigo/internal/app"
)

const (
	throttleLimit  = 10
	throttleWindow = 15 * time.Minute
	maxEntries     = 100_000
)

type throttleEntry struct {
	count       int
	windowStart time.Time
}

// Throttle is a fixed-window failure counter keyed on SHA-256 of the input
// keys (U5: bounded memory, no PII in the structure; keys are never logged).
// On overflow it evicts entries — weakened throttling beats OOM.
type Throttle struct {
	mu      sync.Mutex
	clock   app.Clock
	entries map[[sha256.Size]byte]*throttleEntry
}

func NewThrottle(clock app.Clock) *Throttle {
	return &Throttle{clock: clock, entries: map[[sha256.Size]byte]*throttleEntry{}}
}

func hashKey(key string) [sha256.Size]byte { return sha256.Sum256([]byte(key)) }

// Allowed reports whether all keys are under the failure limit.
func (t *Throttle) Allowed(keys ...string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.clock.Now()
	for _, key := range keys {
		e, ok := t.entries[hashKey(key)]
		if !ok {
			continue
		}
		if now.Sub(e.windowStart) >= throttleWindow {
			delete(t.entries, hashKey(key))
			continue
		}
		if e.count >= throttleLimit {
			return false
		}
	}
	return true
}

// Fail records a failure on every key.
func (t *Throttle) Fail(keys ...string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.clock.Now()
	for _, key := range keys {
		h := hashKey(key)
		e, ok := t.entries[h]
		if !ok || now.Sub(e.windowStart) >= throttleWindow {
			t.evictIfFull(now)
			t.entries[h] = &throttleEntry{count: 1, windowStart: now}
			continue
		}
		e.count++
	}
}

// Success clears the given keys (e.g. the email key after a good login).
func (t *Throttle) Success(keys ...string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, key := range keys {
		delete(t.entries, hashKey(key))
	}
}

// evictIfFull holds the lock. Expired entries go first; if none, drop an
// arbitrary slice of entries (map iteration order is randomized).
func (t *Throttle) evictIfFull(now time.Time) {
	if len(t.entries) < maxEntries {
		return
	}
	removed := 0
	for h, e := range t.entries {
		if now.Sub(e.windowStart) >= throttleWindow {
			delete(t.entries, h)
			removed++
		}
	}
	if removed > 0 {
		return
	}
	for h := range t.entries {
		delete(t.entries, h)
		removed++
		if removed >= maxEntries/100 {
			return
		}
	}
}
