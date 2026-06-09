# Requirements — content-core

**Project:** edigo — open headless CMS (Storyblok-style). **This run's scope:** content core + event architecture. Visual editor, asset management, full user management/RBAC, and webhook/WASM plugin runtimes are explicitly out of scope (future pipeline runs) — but the architecture built here is the foundation they plug into.

## Confirmed decisions

| Decision | Choice |
|---|---|
| Backend language | Go (only fixed constraint from user) |
| Architecture | Hexagonal (ports & adapters); domain core free of framework/DB imports |
| Tenancy | Full multi-space support: Space CRUD, per-space language config, every entity scoped by `space_id` |
| i18n | Field-level translation, full mechanism: `translatable` flag on schema fields, `__i18n__<lang>` storage convention, server-side fallback resolution via `?language=` on the Delivery API |
| Auth (this scope) | Static API tokens, space-scoped, two grades: `management` (read-write) and `delivery` (read-only). Behind a port so real user/RBAC auth slots in later |
| Events | Domain events from every use case → transactional outbox (same Postgres tx) → Watermill forwarder → in-process bus (GoChannel), NATS-swappable |
| Hooks | Synchronous interceptor chain (`Before*` can mutate/veto, `After*` observe) registered via a `HookRegistry` port — the in-process extension point |
| Storage | Postgres; story content as JSONB; no ORM (pgx + plain SQL); migrations via golang-migrate |
| Versioning | Draft + published per story, plus append-only `story_versions` history. No event sourcing |
| Task tracking | Local files in `.sdlc/content-core/tasks/` only |

## Functional requirements

### FR1 — Spaces
- CRUD for spaces via Management API.
- Space config: name, slug, `default_language`, ordered `languages` list (fallback chain is: requested → default).
- All other entities belong to exactly one space; cross-space access is impossible by construction (every repository query filters by `space_id`).

### FR2 — API tokens
- Create/list/revoke tokens per space. Token value shown once at creation; only a hash is stored.
- Grades: `management` grants full read-write on its space; `delivery` grants read-only on the Delivery API and may read `draft` versions (Storyblok "preview token" semantics: a separate `delivery_published_only` flag distinguishes public tokens).
- Bootstrap problem: a root token (env-provided) authorizes space creation and the first management token.

### FR3 — Content-type definitions
- A content type has: name, slug, kind (`root` = addressable story type, `nestable` = blok usable inside fields), and a schema: ordered field definitions.
- Field types (v1): `text`, `textarea`, `richtext` (stored as opaque JSON doc), `number`, `boolean`, `datetime`, `option` (with declared options), `asset` (stored as reference string — asset pillar comes later), `link`, `bloks` (list of nested components, restrictable to a whitelist of nestable types), `reference` (story UUID list).
- Per-field flags: `required`, `translatable`, `default`.
- Schema definitions are themselves validated on save (unknown field type, duplicate field name, bloks whitelist pointing at non-existent type ⇒ 422).
- Deleting a content type in use by stories is rejected (409) — no cascade.

### FR4 — Stories & folder tree
- A story: uuid, name, slug, parent folder, `is_folder` flag, content type (folders have none), position (manual ordering among siblings), JSONB content.
- `full_slug` is materialized from the ancestor path; moving a folder recomputes descendants' `full_slug` in the same transaction. Slug must be unique among siblings.
- Content is a tree of typed components; **every component instance carries a generated stable `_uid`** (server-generated if absent on write). Content is validated against the content type's schema on save: unknown fields rejected, type mismatches rejected, `required` enforced **on publish only** (drafts may be incomplete).
- Translatable field values stored beside defaults as `<field>__i18n__<lang>` keys; only declared space languages accepted.
- CRUD + move + duplicate are not required beyond: create, read, update (draft), delete (soft-delete), move. Duplicate is out of scope.

### FR5 — Versioning & publish
- `save` writes draft content. `publish` validates (full validation incl. required), copies draft → published, stamps `published_at`, emits event. `unpublish` clears published state.
- Every save and publish appends to `story_versions` (story_id, content snapshot, action, created_at). Rollback = read old version, write as new draft. No retention policy in v1.

### FR6 — Delivery API
- Read-only, separately routed (`/cdn/v1`), delivery-token-authed.
- `GET /cdn/v1/stories/{full_slug...}` and `GET /cdn/v1/stories?starts_with=&content_type=&page=&per_page=` .
- `?version=draft|published` (draft requires a non-published-only token; default published).
- `?language=de` resolves translatable fields server-side with fallback to default language; `__i18n__` keys never leak in responses.
- Stories with no published version are 404 under `version=published`.

### FR7 — Domain events (async extension point)
- Every state-changing use case emits typed events: `SpaceCreated/Updated/Deleted`, `ContentTypeCreated/Updated/Deleted`, `StoryCreated/Updated/Moved/Published/Unpublished/Deleted`.
- Events are written to an `outbox` table **in the same transaction** as the state change; a Watermill forwarder relays them to the bus. Guarantee: at-least-once, never an event for a rolled-back change, never a lost event for a committed one. Envelope: event id, type, space_id, entity id, occurred_at, JSON payload (incl. language context where applicable).
- Subscribers register against the bus by event type. Ship one real subscriber as proof: a structured-log audit subscriber.

### FR8 — Synchronous hooks (in-process extension point)
- `HookRegistry` port: extensions register `Before<UseCase>` interceptors (receive the command, may mutate it or return an error ⇒ use case aborts, tx never opens) and `After<UseCase>` observers (post-commit, best-effort).
- Every use case from FR1–FR5 runs its chain. Ship one real hook as proof: a `BeforeStoryPublish` example that vetoes publishing when a configurable field is missing.

## Non-functional requirements
- **NFR1** Domain + application packages import no HTTP, SQL, or Watermill types (enforced by a lint check in CI/tests via depguard or an import test).
- **NFR2** All multi-statement writes transactional; outbox write shares the tx.
- **NFR3** Unit tests for domain logic run with no external dependencies; Postgres integration tests run via testcontainers-go and skip (not fail) when Docker is unavailable.
- **NFR4** API errors are structured JSON (`{error, details}`), correct status codes (401/403/404/409/422).
- **NFR5** Single binary, config via env vars, runs with `docker compose up` (Postgres) + `go run`.

## Out of scope (recorded so nobody asks twice)
Visual editor & bridge protocol, asset upload/transform, users/roles/RBAC, webhook delivery, WASM plugin runtime, folder-level translation (mechanism-free: it's folders + a reference field, both built here), realtime presence/locking, search, caching/CDN layer, GraphQL.
