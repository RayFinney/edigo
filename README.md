# edigo

Open headless CMS (Storyblok-style) — content core. Go, hexagonal architecture, Postgres, event-driven extension points.

## Run locally

```sh
docker compose up -d
$env:EDIGO_DATABASE_URL = "postgres://edigo:edigo@localhost:5432/edigo?sslmode=disable"
$env:EDIGO_ROOT_TOKEN   = "change-me-to-a-long-random-value-min32"
go run ./cmd/edigo
```

`GET /healthz` → `{"status":"ok"}`.

## Configuration

| Env var | Required | Default | Notes |
|---|---|---|---|
| `EDIGO_DATABASE_URL` | yes | — | Postgres connection string. Never logged. |
| `EDIGO_ROOT_TOKEN` | yes (min 32 chars) | — | Bootstrap token: full access, may create spaces. Never logged. |
| `EDIGO_HTTP_ADDR` | no | `:8080` | |
| `EDIGO_MAX_BODY_BYTES` | no | `5242880` (5 MiB) | Request body cap on write endpoints. |

## Security posture

- **Deploy behind TLS.** The binary serves plain HTTP; bearer tokens must not transit untrusted networks unencrypted.
- edigo is headless: content is stored and served as opaque JSON. HTML escaping / sanitization of content (including richtext and link fields) is the **consuming frontend's responsibility**. Responses are always `application/json` with `nosniff`.

## Tests

```sh
go test ./...          # unit tests + architecture guard (integration tests skip without Docker)
go test ./... -count=1 # integration tests run when Docker is available
```

## Extending edigo

Two extension surfaces, both wired at compile time in `cmd/edigo/main.go`:

### Synchronous hooks (in-process, can mutate or veto)

`Before` hooks run **before the use-case transaction opens**; they receive the command, may return a mutated copy, or return an error to veto the whole operation (the error maps to the API response, e.g. a `ValidationError` becomes 422). `After` observers run post-commit; their errors/panics are logged, never propagated. Hooks execute with **full application trust**: there is no runtime registration API, and by convention hooks must not mutate auth-derived command fields (`SpaceID`). Domain validation always runs after the Before chain — a mutated command cannot bypass it.

| Hook point | Command type |
|---|---|
| `space.create` / `space.update` | `app/space.CreateCmd` / `UpdateCmd` |
| `space.delete` | space id (`string`) |
| `token.create` / `token.revoke` | `app/token.CreateCmd` / `RevokeCmd` |
| `contenttype.create` / `contenttype.update` | `app/contenttype.CreateCmd` / `UpdateCmd` |
| `contenttype.delete` | `app/contenttype.DeleteCmd` |
| `story.create` / `story.update` / `story.move` | `app/story.CreateCmd` / `UpdateCmd` / `MoveCmd` |
| `story.delete` | `app/story.DeleteCmd` |
| `story.publish` / `story.unpublish` | `app/story.PublishCmd` |

Reference hook: `internal/adapters/hooks/examples/require_field.go` — set `EDIGO_HOOK_REQUIRE_FIELD=seo_title` and publishing is vetoed until the draft has that field.

### Async domain events (in-process bus, observe)

Every committed state change emits an event through a transactional outbox (at-least-once; never an event for a rolled-back change). Subscribe by event type on topics `edigo.events.<type>`:

`space.created|updated|deleted`, `contenttype.created|updated|deleted`, `story.created|updated|moved|deleted|published|unpublished`

Envelope: `{id, type, space_id, entity_id, occurred_at, payload}` — payloads are slim (ids, slugs, language context), never tokens or full content. Subscriber errors are retried 5×, then the event is dropped with an ERROR log carrying its id (recoverable from the `outbox` table). The bus is Watermill GoChannel in-process today; swapping to NATS touches only `internal/adapters/bus`.

## Architecture

Hexagonal: `internal/domain` (pure, stdlib-only) ← `internal/app` (use cases, ports) ← `internal/adapters` (postgres, httpapi, bus, hooks). Boundaries are enforced by `internal/arch_test.go`, not convention.
