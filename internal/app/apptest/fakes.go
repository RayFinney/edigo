// Package apptest provides hand-written fakes for the shared app ports,
// reused by every use-case test package.
package apptest

import (
	"context"
	"fmt"
	"time"

	"github.com/sunzinet/edigo/internal/domain/event"
)

type Clock struct{ T time.Time }

func (c Clock) Now() time.Time {
	if c.T.IsZero() {
		return time.Date(2026, 6, 9, 12, 0, 0, 0, time.UTC)
	}
	return c.T
}

// IDGen yields deterministic sequential ids: id-1, id-2, ...
type IDGen struct{ n int }

func (g *IDGen) NewID() string {
	g.n++
	return fmt.Sprintf("id-%d", g.n)
}

// Tx is a pass-through transaction: fn runs immediately. Err, when set, is
// returned instead of running fn (simulates begin failure).
type Tx struct{ Err error }

func (t Tx) WithinTx(ctx context.Context, fn func(ctx context.Context) error) error {
	if t.Err != nil {
		return t.Err
	}
	return fn(ctx)
}

// Outbox records appended events. Err, when set, fails the append
// (simulates an in-tx failure after the repo write).
type Outbox struct {
	Events []event.Event
	Err    error
}

func (o *Outbox) Append(_ context.Context, events ...event.Event) error {
	if o.Err != nil {
		return o.Err
	}
	o.Events = append(o.Events, events...)
	return nil
}

// Hooks is a configurable HookRegistry stub. Before, when set, intercepts
// RunBefore; After records every RunAfter call.
type Hooks struct {
	Before     func(useCase string, cmd any) (any, error)
	AfterCalls []string
}

func (h *Hooks) RunBefore(_ context.Context, useCase string, cmd any) (any, error) {
	if h.Before != nil {
		return h.Before(useCase, cmd)
	}
	return cmd, nil
}

func (h *Hooks) RunAfter(_ context.Context, useCase string, _ any) {
	h.AfterCalls = append(h.AfterCalls, useCase)
}
