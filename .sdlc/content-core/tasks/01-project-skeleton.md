# Task 01 — Project skeleton & architecture guardrails

**Goal:** Compilable hexagonal skeleton with DB connectivity, migrations, config, health endpoint, and the import-boundary test that keeps the architecture honest.

## Deliverables
- `go.mod` (`github.com/sunzinet/edigo`), directory layout per 00-context.
- `internal/config`: env parsing (`EDIGO_DATABASE_URL`, `EDIGO_ROOT_TOKEN`, `EDIGO_HTTP_ADDR` default `:8080`), fail-fast on missing required vars.
- `internal/app/ports.go`: port interfaces — `Tx`, `Clock`, `IDGenerator`, `OutboxAppender`, `HookRegistry` (define minimal signatures now; no-op impls in `internal/adapters/hooks/noop.go` and a no-op outbox).
- `internal/adapters/postgres`: pgx pool setup, `TxManager` implementing `app.Tx` (tx-in-context pattern), `migrations/` dir with `0001_init.up/down.sql` (empty placeholder or spaces table if convenient — task 02 owns the real schema), golang-migrate runner with `embed.FS`, applied on startup.
- `internal/adapters/httpapi`: ServeMux setup, request-id + slog logging middleware, `errors.go` (domain error → HTTP status mapping), `GET /healthz` (checks DB ping).
- `cmd/edigo/main.go`: wire config → db → migrate → no-op hooks/outbox → http server, graceful shutdown.
- `internal/arch_test.go`: walks `internal/domain` and `internal/app` packages, fails on forbidden imports (anything beyond stdlib for domain; beyond stdlib+domain for app).
- `docker-compose.yml`: Postgres 16 for local dev. `README.md` stub with run instructions.

## Verify
- `go build ./...` and `go vet ./...` clean.
- `go test ./...` passes; deliberately adding `net/http` import to a domain file makes `arch_test` fail (try it, then revert).
- `docker compose up -d` + `go run ./cmd/edigo` → `GET /healthz` returns 200, migrations table exists.

## Security constraints (from security-review.md)
- MUST: config parsing rejects `EDIGO_ROOT_TOKEN` shorter than 32 characters (fail-fast, same path as missing-var handling). [T1]
- MUST: startup/config logging redacts `EDIGO_DATABASE_URL` and `EDIGO_ROOT_TOKEN`; the config struct is never logged wholesale. [T23]
- MUST: `http.Server` sets `ReadHeaderTimeout` (≤5s), `ReadTimeout`, `WriteTimeout`, `IdleTimeout`. [T14]
- MUST: body-size-limit middleware wraps all write endpoints via `http.MaxBytesReader` (default 5 MiB, env-overridable); exceeding it returns 413 structured JSON. [T11]
- MUST: all responses set `X-Content-Type-Options: nosniff` and `Content-Type: application/json`. [T12]
- MUST: `errors.go` maps only known domain sentinels; any other error returns generic `{"error":"internal"}` with no underlying message, logged server-side with request id. Unit test covers the unknown-error path. [T15]
- MUST: logging middleware never logs request headers (or explicitly strips `Authorization`); inbound `X-Request-Id`, if honored, sanitized to `[A-Za-z0-9-]{1,64}`. [T3, T24]
- MUST: README states the deploy-behind-TLS posture. [T25]
