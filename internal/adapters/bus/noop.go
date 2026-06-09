// Package bus contains the event-side adapters. Task 06 adds the real
// outbox + Watermill forwarder; NoopOutbox keeps use cases wired until then.
package bus

import (
	"context"

	"github.com/sunzinet/edigo/internal/domain/event"
)

type NoopOutbox struct{}

func (NoopOutbox) Append(context.Context, ...event.Event) error { return nil }
