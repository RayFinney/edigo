package session

import "context"

// Gate bounds concurrent argon2 operations (U1): every hash and verify —
// including the dummy-hash path — acquires a slot, so unauthenticated
// logins cannot multiply 64 MiB allocations.
type Gate struct {
	ch chan struct{}
}

func NewGate(n int) *Gate { return &Gate{ch: make(chan struct{}, n)} }

func (g *Gate) Do(ctx context.Context, fn func()) error {
	select {
	case g.ch <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-g.ch }()
	fn()
	return nil
}
