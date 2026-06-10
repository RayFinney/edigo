package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/sunzinet/edigo/internal/app"
	"github.com/sunzinet/edigo/internal/app/authz"
	"github.com/sunzinet/edigo/internal/domain/event"
)

// Outbox implements app.OutboxAppender and the forwarder's source. Append
// writes within the transaction travelling in ctx — an event can never be
// persisted for a rolled-back change.
//
// Forwarded rows are marked (published_at), not deleted: cheap recoverability
// at the cost of table growth; prune operationally if needed.
type Outbox struct {
	tm    *TxManager
	ids   app.IDGenerator
	clock app.Clock
}

func NewOutbox(tm *TxManager, ids app.IDGenerator, clock app.Clock) *Outbox {
	return &Outbox{tm: tm, ids: ids, clock: clock}
}

func (o *Outbox) Append(ctx context.Context, events ...event.Event) error {
	db := o.tm.DB(ctx)
	// actor is server-derived from the request principal — never client
	// input (U24); background work stamps "system".
	actor := authz.PrincipalFrom(ctx).Actor()
	for _, ev := range events {
		payload, err := json.Marshal(ev)
		if err != nil {
			return fmt.Errorf("outbox: marshal %s: %w", ev.Type(), err)
		}
		var spaceID any // user events are space-less; the column is nullable
		if s := ev.SpaceID(); s != "" {
			spaceID = s
		}
		if _, err := db.Exec(ctx, `
			INSERT INTO outbox (id, event_type, space_id, entity_id, actor, payload, occurred_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			o.ids.NewID(), ev.Type(), spaceID, ev.EntityID(), actor, payload, o.clock.Now()); err != nil {
			return mapError(err)
		}
	}
	return nil
}

// FetchUnpublished locks (SKIP LOCKED) and returns up to limit pending rows
// as envelopes; call within a transaction together with MarkPublished.
func (o *Outbox) FetchUnpublished(ctx context.Context, limit int) ([]event.Envelope, error) {
	rows, err := o.tm.DB(ctx).Query(ctx, `
		SELECT id, event_type, space_id, entity_id, actor, payload, occurred_at
		FROM outbox WHERE published_at IS NULL
		ORDER BY occurred_at, id
		LIMIT $1
		FOR UPDATE SKIP LOCKED`, limit)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	var out []event.Envelope
	for rows.Next() {
		var env event.Envelope
		var spaceID *string
		if err := rows.Scan(&env.ID, &env.Type, &spaceID, &env.EntityID, &env.Actor, &env.Payload, &env.OccurredAt); err != nil {
			return nil, mapError(err)
		}
		if spaceID != nil {
			env.SpaceID = *spaceID
		}
		out = append(out, env)
	}
	return out, rows.Err()
}

func (o *Outbox) MarkPublished(ctx context.Context, ids []string, at time.Time) error {
	_, err := o.tm.DB(ctx).Exec(ctx,
		`UPDATE outbox SET published_at = $2 WHERE id = ANY($1)`, ids, at)
	return mapError(err)
}
