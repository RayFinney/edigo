# Task 06 — Event bus: transactional outbox + Watermill

**Goal:** Replace the no-op outbox with the real async extension backbone: events written transactionally, forwarded to an in-process bus, consumable by registered subscribers. At-least-once, never phantom, never lost.

## Deliverables
- Postgres: migration `0006` — `outbox` table per watermill-sql schema requirements (or custom: `{id, event_type, space_id, entity_id, payload JSONB, occurred_at, published bool}` if hand-rolling the forwarder is simpler — decide in-task, prefer watermill-sql's Forwarder component if it fits cleanly, hand-roll a small poller otherwise; **note the choice and why in the task log**).
- `internal/adapters/postgres/outbox.go`: real `OutboxAppender` — serializes `event.Envelope` into the outbox using the tx from ctx (replaces no-op from task 01; no use-case changes — that was the point).
- `internal/adapters/bus/`:
  - Watermill GoChannel pub/sub setup.
  - Forwarder: relays committed outbox rows → bus topic `edigo.events.<event_type>`, marks/deletes forwarded rows. Runs as a goroutine started from main, stops on shutdown.
  - `Subscribe(eventType string, handler func(ctx, event.Envelope) error)` registration API; handler error → Watermill retry (cap + log, no poison-pill queue in v1 — log and drop after N retries, N=5).
- Proof subscriber: `bus/subscribers/audit.go` — structured slog line per event (type, space, entity, occurred_at). Registered in main.
- `cmd/edigo/main.go`: wire real outbox + forwarder + bus; ordering: bus before HTTP server, drained on shutdown.

## Verify
- Unit: envelope serialization round-trip; subscriber dispatch by type.
- Integration (the critical one): (1) create story → audit log line observed (poll with timeout); (2) **rollback test** — force a use case to fail after outbox append (fake repo error inside tx) → no event ever delivered; (3) restart-safety — row written, forwarder stopped before relay, new forwarder instance picks it up.

## Security constraints (from security-review.md)
- MUST: event payloads never contain raw token values or full story content (slim payloads: ids, full_slug, language context — as specified). [T17]
- MUST: the audit subscriber logs envelope metadata only (`type, space_id, entity_id, occurred_at`), never `Payload`. [T17]
- MUST: retry-exhaustion drop logged at `ERROR` with event id + type (recoverability). [T18]
- MUST: bus handler dispatch recovers panics in subscribers (log, continue; one panicking subscriber cannot kill the forwarder/process). [T20]
