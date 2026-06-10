// Package subscribers holds the built-in bus subscribers.
package subscribers

import (
	"context"
	"log/slog"

	"github.com/sunzinet/edigo/internal/domain/event"
)

// AllEventTypes enumerates the bus topics the audit subscriber listens on.
// Extend when new event types are added (events.go is the source of truth).
var AllEventTypes = []string{
	"space.created", "space.updated", "space.deleted",
	"contenttype.created", "contenttype.updated", "contenttype.deleted",
	"story.created", "story.updated", "story.moved", "story.deleted",
	"story.published", "story.unpublished",
	"asset.uploaded", "asset.updated", "asset.deleted",
	"user.created", "user.updated", "user.deleted",
	"role.created", "role.updated", "role.deleted",
	"membership.created", "membership.deleted",
}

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
