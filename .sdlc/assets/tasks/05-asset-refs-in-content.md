# Task 05 — Asset references validated in story content

## Deliverables
- `internal/domain/story/content.go`: asset field values must be UUID-format strings (tighten the current "any string" rule); add `CollectAssetRefs(schema, resolve, content) ([]string, error)` — schema-driven walk (incl. nested bloks, incl. `__i18n__` variants? NO — asset fields are not translatable per run-1 rules; assert that stays true).
- `internal/app/story/service.go`: `validateStoryContent` gains an `AssetChecker` port (`ExistAll(ctx, spaceID, ids []string) (missing []string, err error)`); missing/deleted/cross-space refs → 422 with per-path details mapped from collected refs.
- `internal/adapters/postgres/assets.go`: `ExistAll` via `WHERE id = ANY($1) AND space_id = $2 AND deleted_at IS NULL`.
- Asset deletion does not cascade into content (documented in docs task); deleting an asset referenced by a published story is allowed.
- Unit: collect-refs table (top level, nested blok, multiple), missing ref 422 detail path; integration: story with valid asset ref publishes; ref to other-space asset → 422; ref to deleted asset → 422 on next save.

## Verify
- Full suite green. Commit: `task 05: asset reference validation in content`.

## Security constraints (from security-review.md)
- The 422 detail uses one undifferentiated message ("unknown asset") for nonexistent, soft-deleted, and cross-space — no oracle. [A17]
- `ExistAll` is exactly `WHERE id = ANY($1) AND space_id = $2 AND deleted_at IS NULL` — never load-then-filter in Go. [A17]
- Asset field values validated as UUID-shaped at the schema layer before hitting the DB. [A17]
- Asset fields stay non-translatable (no `__i18n__` variants can hide refs from collection). [A17]
