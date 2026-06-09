# Task 03 — Content-type definitions & schema model

**Goal:** The schema system: define content types whose schemas later validate story content. This is the contract the whole CMS (and eventually the visual editor's form generator) hangs on.

## Deliverables
- `internal/domain/contenttype`:
  - `ContentType{ID, SpaceID, Name, Slug, Kind, Schema, CreatedAt, UpdatedAt}`; `Kind` ∈ {root, nestable}.
  - `Schema` = ordered `[]Field`; `Field{Name, Type, Required, Translatable, Default any, Options []string, BlokWhitelist []string}`.
  - `FieldType` enum: `text, textarea, richtext, number, boolean, datetime, option, asset, link, bloks, reference`.
  - **Schema self-validation** (`Schema.Validate()`): unique field names matching `[a-z][a-z0-9_]*`; reserved names rejected (`component`, `_uid`, anything containing `__i18n__`); `option` requires non-empty Options; `Options`/`BlokWhitelist` only on their respective types; `Default` type-checked against field type; `translatable` only on `text, textarea, richtext, option, link` (value-shaped fields).
  - Events: `ContentTypeCreated/Updated/Deleted`.
- `internal/app/contenttype`: CRUD use cases (canonical shape). Cross-aggregate checks in the use case: `BlokWhitelist` entries must reference existing **nestable** types in the same space (422 otherwise); delete rejected with 409 if any story uses the type (repo count; stories arrive in task 04 — implement the check against the table now, it's simply 0 until then); slug unique per space.
- Postgres: `content_types` table (migration `0003`), schema as JSONB, unique `(space_id, slug)`.
- `httpapi`: `POST/GET/PUT/DELETE /mgmt/v1/spaces/{spaceId}/content-types[/{id}]`. 422 responses carry per-field validation details (NFR4).

## Verify
- Unit: exhaustive table-driven `Schema.Validate()` tests (each rule has a failing case); update use case re-validates whitelist.
- Integration: create nestable `hero`, create root `page` with bloks field whitelisting `hero`; whitelist pointing at `page` (root) → 422; duplicate slug → 409.

## Security constraints (from security-review.md)
- MUST: single-row content-type queries are `WHERE id = $1 AND space_id = $2`; never load-by-id then check space in Go. [T5]
- MUST: `Schema.Validate()` reserved-name rule rejects any field name containing the substring `__i18n__`; explicit failing test case for `title__i18n__de` as a field name. [T9]
- MUST: `BlokWhitelist` cross-aggregate check resolves candidate types within the same `space_id` only. [T5]
