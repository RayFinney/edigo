// Package janitor implements retention pruning for operational tables:
// dispatched outbox rows, settled webhook deliveries, and story `save`
// versions beyond a per-story keep window. `publish` versions are NEVER
// pruned — they are the restore/audit anchors (R5). A window of 0 disables
// that prune type; it never means "delete everything" (R7).
package janitor

import (
	"context"
	"time"

	"github.com/sunzinet/edigo/internal/app"
)

// Store is the pruning port. Implementations must delete in bounded chunks
// (R6) and report the number of rows removed.
type Store interface {
	PurgeOutbox(ctx context.Context, before time.Time) (int64, error)
	PurgeDeliveries(ctx context.Context, before time.Time) (int64, error)
	// PruneSaveVersions removes `save` versions beyond the newest keep per
	// story; `publish` versions are excluded by the implementation (R5).
	PruneSaveVersions(ctx context.Context, keep int) (int64, error)
}

type logger interface {
	Info(msg string, args ...any)
	Warn(msg string, args ...any)
}

type Config struct {
	OutboxAge   time.Duration // 0 = skip
	DeliveryAge time.Duration // 0 = skip
	KeepSaves   int           // 0 = skip
}

type Service struct {
	store Store
	clock app.Clock
	log   logger
	cfg   Config
}

func NewService(store Store, clock app.Clock, log logger, cfg Config) *Service {
	return &Service{store: store, clock: clock, log: log, cfg: cfg}
}

// RunOnce executes one pruning pass. Errors are logged per prune type and
// never abort the remaining types (fail-open availability posture).
func (s *Service) RunOnce(ctx context.Context) {
	now := s.clock.Now()
	if s.cfg.OutboxAge > 0 {
		if n, err := s.store.PurgeOutbox(ctx, now.Add(-s.cfg.OutboxAge)); err != nil {
			s.log.Warn("janitor: outbox purge failed", "err", err)
		} else if n > 0 {
			s.log.Info("janitor: outbox rows purged", "count", n)
		}
	}
	if s.cfg.DeliveryAge > 0 {
		if n, err := s.store.PurgeDeliveries(ctx, now.Add(-s.cfg.DeliveryAge)); err != nil {
			s.log.Warn("janitor: delivery purge failed", "err", err)
		} else if n > 0 {
			s.log.Info("janitor: delivery rows purged", "count", n)
		}
	}
	if s.cfg.KeepSaves > 0 {
		if n, err := s.store.PruneSaveVersions(ctx, s.cfg.KeepSaves); err != nil {
			s.log.Warn("janitor: version prune failed", "err", err)
		} else if n > 0 {
			s.log.Info("janitor: save versions pruned", "count", n)
		}
	}
}

// Loop runs RunOnce every interval until the context ends.
func (s *Service) Loop(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.RunOnce(ctx)
		}
	}
}
