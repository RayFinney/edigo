# Task 04 — Stories, folder tree, content validation

**Goal:** The content heart: stories as schema-validated component trees in a folder hierarchy with materialized `full_slug`.

## Deliverables
- `internal/domain/story`:
  - `Story{ID, UUID, SpaceID, Name, Slug, FullSlug, ParentID *ID, IsFolder, ContentTypeID *ID, Position, Content map[string]any, CreatedAt, UpdatedAt, DeletedAt *time}`. Folders: no content type, no content. Stories: content type required.
  - **Content validation** against a `contenttype.Schema` (`ValidateContent(schema, resolve func(slug) (*Schema, bool), content, mode)`): unknown keys rejected (except `_uid`, `component`, valid `__i18n__` keys); per-type value checks; `bloks` fields recurse — each element needs `component` (in whitelist) and is validated against that nestable schema via `resolve`; `mode` ∈ {draft, publish} — `required` enforced only in publish mode. i18n keys (`f__i18n__de`): base field must exist + be translatable, lang must be in allowed set, value same type as base.
  - `_uid` assignment: walk content, generate (via IDGenerator) where missing.
  - Slug/tree invariants: slug format, unique among siblings, parent must be folder, no cycles on move (parent not in own subtree).
  - Events: `StoryCreated/Updated/Moved/Deleted` (payload incl. full_slug, and old/new full_slug on move).
- `internal/app/story`: `CreateStory`, `UpdateStory` (draft content save), `MoveStory`, `DeleteStory` (soft), `GetStory`, `ListStories` (by parent, by content type, pagination). Move recomputes `full_slug` for the node **and all descendants in one tx**.
- Postgres: `stories` table (migration `0004`): JSONB content, `(space_id, parent_id, slug)` unique partial index (where deleted_at is null), index on `full_slug`, FK to content_types (restrict). Descendant update via recursive CTE.
- `httpapi`: `POST/GET/PUT/DELETE /mgmt/v1/spaces/{spaceId}/stories[/{id}]`, `PUT .../stories/{id}/move {parent_id, position}`. List supports `?folder=`, `?content_type=`, `?page/per_page`.

## Verify
- Unit: content validation table (valid tree, unknown field, bad blok component, missing required in publish vs draft, bad i18n key/lang/type, nested blok recursion 3 deep); `_uid` injection; move-cycle rejection.
- Integration: build `/blog/post-1`, move `blog` under `archive` → post-1 full_slug becomes `archive/blog/post-1`; sibling slug conflict → 409; story content referencing whitelisted blok round-trips.

## Security constraints (from security-review.md)
- MUST: story/folder slug validated against `^[a-z0-9-]+$`, non-empty — no dots or slashes can ever enter `full_slug` (traversal-free by construction). [T10]
- MUST: the descendant-recompute recursive CTE filters by `space_id` in both anchor and recursive members; integration test proves a move in space A cannot touch an identically shaped tree in space B. [T6]
- MUST: `ValidateContent` enforces max nesting depth 32, returning `ErrValidation`; unit tests at the boundary (±1). [T11]
- MUST: `reference` field values validated as UUID-formatted strings; document that v1 stores but never dereferences them, and any future resolution must be `space_id`-scoped. [T13]
- MUST: every story read query (get, list, and later delivery lookups) filters `deleted_at IS NULL`. [T8]
- MUST: `ListStories` bounds-checks pagination (`page>=1`, `1<=per_page<=100`); all filters passed as SQL parameters; no `fmt.Sprintf` of request-derived values into SQL; `LIKE` metacharacters escaped where prefix matching is used. [T16]
