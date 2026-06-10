package webhook

import (
	"context"
	"encoding/json"

	"github.com/sunzinet/edigo/internal/app"
	"github.com/sunzinet/edigo/internal/domain/event"
	"github.com/sunzinet/edigo/internal/domain/webhook"
)

// NewEnqueueSubscriber returns the bus handler that fans events out into
// delivery rows. Space-less envelopes enqueue nothing (W16).
func NewEnqueueSubscriber(subs SubscriptionRepo, deliveries interface {
	Enqueue(ctx context.Context, d webhook.Delivery) error
}, ids app.IDGenerator, clock app.Clock) func(ctx context.Context, env event.Envelope) error {
	return func(ctx context.Context, env event.Envelope) error {
		if env.SpaceID == "" {
			return nil
		}
		matched, err := subs.ListEnabledForEvent(ctx, env.SpaceID, env.Type)
		if err != nil {
			return err
		}
		if len(matched) == 0 {
			return nil
		}
		payload, err := json.Marshal(env)
		if err != nil {
			return err
		}
		now := clock.Now()
		for _, sub := range matched {
			if err := deliveries.Enqueue(ctx, webhook.Delivery{
				ID: ids.NewID(), SubscriptionID: sub.ID,
				EventID: env.ID, EventType: env.Type, Payload: payload,
				Status: webhook.StatusPending, NextAttemptAt: now,
				CreatedAt: now, UpdatedAt: now,
			}); err != nil {
				return err
			}
		}
		return nil
	}
}
