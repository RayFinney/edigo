// Package editlock provides the in-memory lock store (single-binary v1, V8):
// locks vanish on restart and are not shared across instances.
package editlock

import (
	"context"
	"sync"
	"time"

	appeditlock "github.com/sunzinet/edigo/internal/app/editlock"
)

type key struct{ space, story string }

type MemoryStore struct {
	mu    sync.Mutex
	locks map[key]appeditlock.Lock
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{locks: map[key]appeditlock.Lock{}}
}

func (m *MemoryStore) Acquire(_ context.Context, spaceID, storyID string, holder appeditlock.Holder, expiresAt time.Time, force bool, now time.Time) (appeditlock.Lock, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := key{spaceID, storyID}
	cur, held := m.locks[k]
	if held && now.Before(cur.ExpiresAt) && cur.Holder.ID != holder.ID && !force {
		return cur, false // live foreign lock, no force: conflict
	}
	lock := appeditlock.Lock{Holder: holder, ExpiresAt: expiresAt}
	m.locks[k] = lock
	return lock, true
}

func (m *MemoryStore) Get(_ context.Context, spaceID, storyID string, now time.Time) (appeditlock.Lock, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := key{spaceID, storyID}
	cur, held := m.locks[k]
	if !held || !now.Before(cur.ExpiresAt) {
		delete(m.locks, k) // lazy expiry
		return appeditlock.Lock{}, false
	}
	return cur, true
}

func (m *MemoryStore) Release(_ context.Context, spaceID, storyID, holderID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := key{spaceID, storyID}
	if cur, held := m.locks[k]; held && cur.Holder.ID == holderID {
		delete(m.locks, k)
	}
}
