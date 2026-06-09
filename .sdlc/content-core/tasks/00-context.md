# Shared implementation context — content-core

Read this before every task increment. It defines the layout, conventions, and architectural rules all tasks follow.

## Module & layout

Module: `github.com/sunzinet/edigo` (rename in one place if needed). Go ≥ 1.22.

```
cmd/edigo/main.go            # wiring: config, db, bus, hooks, http server
internal/
  domain/                    # pure: entities, value objects, domain errors, events
    space/  contenttype/  story/
    event/                   # event types + Envelope (no Watermill imports)
  app/                       # use cases (application services), ports
    ports.go                 # repository, tx, bus-publisher, hook-registry, clock, id-gen ports
    space/  contenttype/  story/
  adapters/
    postgres/                # pgx repos, tx manager, outbox writer, migrations/
    httpapi/                 # management + delivery handlers, middleware, DTOs
    bus/                     # watermill: gochannel bus, sql-outbox forwarder, subscribers
    hooks/                   # in-memory HookRegistry implementation + example hooks
  config/
```

## Hard rules (NFR1 — tested, not aspirational)

- `internal/domain/...` imports: stdlib only.
- `internal/app/...` imports: stdlib + `internal/domain`. **No pgx, no net/http, no watermill.**
- Adapters depend inward, never on each other (httpapi calls app use cases, never postgres directly).
- An import-boundary test (`internal/arch_test.go`, walks packages with `go/build`) fails the build on violations. Task 01 creates it.

## Cross-cutting conventions

- **IDs**: UUIDv7 via `github.com/google/uuid`, generated through an `IDGenerator` port (deterministic in tests). Component `_uid`s use the same generator.
- **Time**: `Clock` port. Never `time.Now()` outside adapters/main.
- **Errors**: domain sentinel errors (`ErrNotFound`, `ErrConflict`, `ErrValidation{Details}`, `ErrForbidden`) mapped to HTTP in one place (`httpapi/errors.go`).
- **Transactions**: `app.Tx` port — `WithinTx(ctx, func(ctx) error)`; the pgx adapter stashes the tx in ctx; repos pick it up. Outbox writes use the same ctx/tx.
- **Use case shape** (every state-changing use case, established in task 02, copied thereafter):
  1. run `Before<X>` hook chain (may mutate cmd / veto)
  2. `WithinTx`: load → domain logic → save → `outbox.Append(events...)`
  3. post-commit: run `After<X>` observers (best-effort, log on error)
- **Events**: defined in `domain/event` as plain structs + a `Type() string`. `Envelope{ID, Type, SpaceID, EntityID, OccurredAt, Payload json.RawMessage}`. Payload includes language context where applicable.
- **JSON content**: story content handled as `map[string]any` in domain (validated structurally), persisted as JSONB. i18n keys: `<field>__i18n__<lang>` — constant + helpers in `domain/story/i18n.go`, the only place that string format lives.
- **SQL**: plain SQL with pgx/v5, one `queries.go` per aggregate in the postgres adapter. Migrations: golang-migrate, embedded via `embed.FS`, applied on startup.
- **HTTP**: stdlib `net/http` ServeMux (1.22 patterns). Middleware: hand-rolled (auth, request-id, logging via `slog`). DTOs separate from domain structs.
- **Config**: env vars, parsed in `internal/config`. `EDIGO_DATABASE_URL`, `EDIGO_ROOT_TOKEN`, `EDIGO_HTTP_ADDR`.

## Testing conventions

- Domain/app: pure unit tests, table-driven, fakes for ports (hand-written, in `internal/app/<x>/fakes_test.go`).
- Postgres adapter: integration tests with `testcontainers-go`; guard with `testing.Short()` + Docker-availability check → `t.Skip`, never fail.
- HTTP: `httptest` against real handlers with fake use cases for unit level; one happy-path wired test per API group in integration tests.
- Run everything: `go test ./...` (short mode skips containers).

## Dependency budget (keep it this small)

`pgx/v5`, `golang-migrate/migrate/v4`, `google/uuid`, `watermill` + `watermill-sql` (task 06 only), `testcontainers-go` (test only). Anything else needs a reason in the task notes.

## Task order & dependencies

01 skeleton → 02 spaces+tokens+auth → 03 content types → 04 stories+tree → 05 versioning+publish → 06 events+outbox → 07 hooks → 08 i18n+delivery API.

Tasks 02–05 call the hook/outbox **ports** from day one with no-op implementations wired in main; 06 and 07 replace the no-ops with the real bus/registry. This avoids retro-wiring every use case.
