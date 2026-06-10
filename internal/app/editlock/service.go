// Package editlock implements soft single-editor locks for stories. Locks
// are ephemeral coordination state (TTL-based, takeover allowed) — they are
// not a security boundary and are deliberately not audited (V10); RBAC on
// the HTTP routes is the boundary.
package editlock

import (
	"context"
	"time"

	"github.com/sunzinet/edigo/internal/app"
)

// Holder identifies the editor holding a lock (email feeds the banner, V9).
type Holder struct {
	ID    string
	Email string
}

type Lock struct {
	Holder    Holder
	ExpiresAt time.Time
}

// Store is the lock storage port. The v1 adapter is in-memory: locks do not
// survive a restart and do not replicate across instances (single-binary v1,
// V8) — clients re-converge via heartbeat/poll.
type Store interface {
	// Acquire takes or renews the lock; force steals a live foreign lock.
	// Returns the resulting lock and whether the caller now holds it.
	Acquire(ctx context.Context, spaceID, storyID string, holder Holder, expiresAt time.Time, force bool, now time.Time) (Lock, bool)
	// Get returns the live lock, if any.
	Get(ctx context.Context, spaceID, storyID string, now time.Time) (Lock, bool)
	// Release frees the lock if held by holderID (foreign locks are left alone).
	Release(ctx context.Context, spaceID, storyID, holderID string)
}

type Service struct {
	store Store
	clock app.Clock
	ttl   time.Duration
}

func NewService(store Store, clock app.Clock, ttl time.Duration) *Service {
	return &Service{store: store, clock: clock, ttl: ttl}
}

func (s *Service) Acquire(ctx context.Context, spaceID, storyID string, holder Holder, force bool) (Lock, bool) {
	now := s.clock.Now()
	return s.store.Acquire(ctx, spaceID, storyID, holder, now.Add(s.ttl), force, now)
}

func (s *Service) Get(ctx context.Context, spaceID, storyID string) (Lock, bool) {
	return s.store.Get(ctx, spaceID, storyID, s.clock.Now())
}

func (s *Service) Release(ctx context.Context, spaceID, storyID, holderID string) {
	s.store.Release(ctx, spaceID, storyID, holderID)
}
