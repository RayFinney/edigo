// Package event defines domain events and the transport envelope.
// Events are plain structs; the outbox adapter serializes the event struct
// itself as the envelope payload. Payloads must stay slim: ids, slugs,
// language context — never raw tokens, never full story content.
package event

import (
	"encoding/json"
	"time"
)

// Event is implemented by every domain event.
type Event interface {
	Type() string
	SpaceID() string
	EntityID() string
}

// Envelope is the wire format written to the outbox and delivered on the bus.
type Envelope struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	SpaceID  string `json:"space_id"`
	EntityID string `json:"entity_id"`
	// Actor is the acting principal: "root", "token:<id>", "user:<id>" or
	// "system" — always server-derived, never client input (U24).
	Actor      string          `json:"actor"`
	OccurredAt time.Time       `json:"occurred_at"`
	Payload    json.RawMessage `json:"payload"`
}
