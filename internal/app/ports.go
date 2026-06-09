// Package app holds the ports shared by all use-case packages.
// App packages may import only the standard library and domain packages
// (enforced by internal/arch_test.go).
package app

import (
	"context"
	"io"
	"time"

	"github.com/sunzinet/edigo/internal/domain/event"
)

// Tx runs fn inside a database transaction. The transaction travels in the
// context; repositories and the outbox pick it up from there.
type Tx interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}

type Clock interface {
	Now() time.Time
}

// IDGenerator yields UUIDv7 strings. Also used for component _uid values.
type IDGenerator interface {
	NewID() string
}

// OutboxAppender persists events in the surrounding transaction (same ctx).
type OutboxAppender interface {
	Append(ctx context.Context, events ...event.Event) error
}

// BlobStore is the binary storage port (S3-compatible in production).
// Keys are "<spaceID>/<assetID>/<filename>", built exclusively by the asset
// domain's StorageKey helper.
type BlobStore interface {
	Put(ctx context.Context, key, contentType string, size int64, r io.Reader) error
	// Get returns the object stream and its size; domain.ErrNotFound for
	// missing keys.
	Get(ctx context.Context, key string) (io.ReadCloser, int64, error)
	// Delete is idempotent: deleting a missing key is not an error.
	Delete(ctx context.Context, key string) error
}

// BeforeHook may return a mutated command or an error to veto the use case.
type BeforeHook func(ctx context.Context, cmd any) (any, error)

// AfterHook observes a completed use case post-commit; errors/panics in
// observers never fail the use case.
type AfterHook func(ctx context.Context, result any)

// HookRegistry is the synchronous extension point. Use cases run their
// Before chain prior to opening a transaction and their After observers
// post-commit. Registration is compile-time wiring in main, not a port
// concern.
type HookRegistry interface {
	RunBefore(ctx context.Context, useCase string, cmd any) (any, error)
	RunAfter(ctx context.Context, useCase string, result any)
}
