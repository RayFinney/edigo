package bus

import (
	"context"
	"log/slog"
	"time"

	"github.com/sunzinet/edigo/internal/app"
	"github.com/sunzinet/edigo/internal/domain/event"
)

// OutboxSource is the forwarder's view of the outbox (postgres.Outbox).
type OutboxSource interface {
	FetchUnpublished(ctx context.Context, limit int) ([]event.Envelope, error)
	MarkPublished(ctx context.Context, ids []string, at time.Time) error
}

// Forwarder relays committed outbox rows to the bus. Fetch (locked), publish,
// and mark share one transaction: a crash before commit republishes on the
// next tick — at-least-once, never lost.
type Forwarder struct {
	source   OutboxSource
	tx       app.Tx
	clock    app.Clock
	bus      *Bus
	log      *slog.Logger
	interval time.Duration
	batch    int
}

func NewForwarder(source OutboxSource, tx app.Tx, clock app.Clock, b *Bus, log *slog.Logger) *Forwarder {
	return &Forwarder{
		source: source, tx: tx, clock: clock, bus: b, log: log,
		interval: 250 * time.Millisecond, batch: 100,
	}
}

// Run polls until ctx is cancelled. Errors are logged and retried on the
// next tick, never fatal.
func (f *Forwarder) Run(ctx context.Context) {
	ticker := time.NewTicker(f.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := f.tick(ctx); err != nil && ctx.Err() == nil {
				f.log.Error("forwarder: tick failed", "err", err)
			}
		}
	}
}

func (f *Forwarder) tick(ctx context.Context) error {
	for {
		var forwarded int
		err := f.tx.WithinTx(ctx, func(ctx context.Context) error {
			envs, err := f.source.FetchUnpublished(ctx, f.batch)
			if err != nil {
				return err
			}
			if len(envs) == 0 {
				return nil
			}
			ids := make([]string, 0, len(envs))
			for _, env := range envs {
				if err := f.bus.Publish(env); err != nil {
					return err
				}
				ids = append(ids, env.ID)
			}
			forwarded = len(ids)
			return f.source.MarkPublished(ctx, ids, f.clock.Now())
		})
		if err != nil || forwarded < f.batch {
			return err
		}
	}
}
