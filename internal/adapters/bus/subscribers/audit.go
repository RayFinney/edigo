// Package subscribers holds the built-in bus subscribers.
package subscribers

import (
	"context"
	"log/slog"
	"slices"

	"github.com/sunzinet/edigo/internal/domain/event"
)

// AllEventTypes enumerates the bus topics the audit subscriber listens on:
// every space-scoped type plus the instance-level (space-less) ones.
var AllEventTypes = slices.Concat(event.SpaceScopedTypes, event.InstanceTypes)

// Audit logs one structured line per event — envelope metadata only, never
// the payload (T17).
func Audit(log *slog.Logger) func(ctx context.Context, env event.Envelope) error {
	return func(_ context.Context, env event.Envelope) error {
		log.Info("audit",
			"event_id", env.ID,
			"event_type", env.Type,
			"space_id", env.SpaceID,
			"entity_id", env.EntityID,
			"actor", env.Actor,
			"occurred_at", env.OccurredAt,
		)
		return nil
	}
}
