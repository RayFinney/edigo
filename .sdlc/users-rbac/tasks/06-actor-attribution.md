# Task 06 — Actor attribution (closes T22)

- `postgres.Outbox.Append`: envelope/outbox row gains `actor` (from `authz.PrincipalFrom(ctx).Actor()`); migration addendum 0009: `outbox ADD COLUMN actor text NOT NULL DEFAULT 'system'`; forwarder carries it; `event.Envelope.Actor`.
- Story versions: `AppendVersion` writes `created_by` = actor; version DTO exposes it.
- Audit subscriber logs `actor`.
- Unit: outbox row carries actor; version row carries actor. Integration: user-session write → version created_by == `user:<id>`; root write → `root`.
- Verify + commit: `task 06: actor attribution in events, versions, audit`.

## Security constraints (from security-review.md)
- actor derived exclusively from authz.PrincipalFrom(ctx); no request field can influence it; absent -> "system". [U24]
- No emails in envelopes, outbox rows, created_by, or audit lines — id-strings only. [U23]
- Audit subscriber stays metadata-only (T17): type, space, entity, occurred_at, actor.
