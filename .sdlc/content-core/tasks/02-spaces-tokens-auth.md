# Task 02 — Spaces, API tokens, auth middleware

**Goal:** Multi-tenancy root: Space CRUD, token issuance, and the auth middleware every later endpoint sits behind. Establishes the canonical use-case shape (hooks → tx → outbox → after-observers) all later tasks copy.

## Deliverables
- `internal/domain/space`: `Space{ID, Name, Slug, DefaultLanguage, Languages []string, CreatedAt, UpdatedAt}` + invariants (slug format `[a-z0-9-]+`, default language must be in languages, languages non-empty, no duplicates). Domain events: `SpaceCreated/Updated/Deleted`.
- `internal/domain/token`: `APIToken{ID, SpaceID, Name, Hash, Grade, PublishedOnly, CreatedAt}`; `Grade` ∈ {management, delivery}. Raw token format: `edg_<32 bytes base62>`; SHA-256 hash stored. Generation behind a port (`TokenSource`) for testability.
- `internal/app/space`: use cases `CreateSpace`, `UpdateSpace`, `DeleteSpace`, `GetSpace`, `ListSpaces` following the canonical shape (Before/After hooks, tx, outbox append). `DeleteSpace` is hard-delete cascading tokens but **rejected (409) once the space has content types or stories** (checked via repo count — later tasks make this real).
- `internal/app/token`: `CreateToken` (returns raw token once), `ListTokens` (no hashes/raw), `RevokeToken`.
- Postgres adapter: `spaces`, `api_tokens` tables (migration `0002`), repos with space_id scoping.
- `httpapi`: management routes `POST/GET/PUT/DELETE /mgmt/v1/spaces[/{id}]`, `POST/GET/DELETE /mgmt/v1/spaces/{id}/tokens[/{tokenId}]`.
- **Auth middleware** (`httpapi/auth.go`): `Authorization: Bearer <token>`. Resolves: root token (env, constant-time compare) → full access incl. space creation; management token → its space only; delivery token → rejected on `/mgmt`. Injects `AuthContext{SpaceID, Grade, IsRoot}` into ctx. Space-scoped routes verify path space == token space (403 otherwise).

## Verify
- Unit: space invariants table-driven; token hashing; use case emits `SpaceCreated` to fake outbox; veto from fake Before-hook prevents repo call.
- Integration (testcontainers): create space → create token → use token to GET the space; wrong-space token → 403; revoked token → 401.

## Security constraints (from security-review.md)
- MUST: root-token check uses `crypto/subtle.ConstantTimeCompare` over `sha256(presented)` vs `sha256(configured)` (hash-first to avoid length leak). [T1]
- MUST: production `TokenSource` derives the 32 token bytes from `crypto/rand` (inject `crypto/rand.Reader` in main; fakes only in tests). [T2]
- MUST: raw token value appears exactly once — in the `CreateToken` HTTP response — and never in logs, domain events, or outbox payloads. No `TokenCreated` domain event. `ListTokens` returns neither hash nor raw value. [T3]
- MUST: token auth resolves by exact SHA-256 hash lookup; revocation is a row delete, effective on the next request (no in-process token cache in v1). [T4]
- MUST: space `Languages` entries validated against `^[a-z]{2}(-[a-zA-Z]{2})?$`; codes containing `_` rejected so they can never collide with the `__i18n__` key grammar. [T9]
- MUST: `DeleteSpace`'s emptiness check and the token cascade execute in one transaction; `content_types.space_id` and `stories.space_id` FKs use `ON DELETE RESTRICT` as backstop. [T26]
- MUST: wrong-space-token → 403 uniformly, on every space-scoped route added in later tasks. Repo convention: single-row queries are `WHERE id = $1 AND space_id = $2`, never load-by-id-then-check in Go. [T5]
