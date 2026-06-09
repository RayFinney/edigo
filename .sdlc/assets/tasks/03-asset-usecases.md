# Task 03 — Asset use cases & repositories

## Deliverables
- `internal/app/asset/service.go` (canonical shape: hooks → tx(write+outbox) → after):
  - `Upload(ctx, UploadCmd{SpaceID, FolderID *, Filename, Body io.Reader, DeclaredSize int64})`: sniff first 512 bytes (`http.DetectContentType`), allowlist check + extension cross-check (422), dimensions for png/jpeg/gif via `image.DecodeConfig` over a buffered prefix, sanitize filename, `BlobStore.Put` streaming, then tx: insert row + outbox. Storage put happens BEFORE the tx; on tx failure, best-effort blob cleanup (logged).
  - `Update(ctx, UpdateCmd{SpaceID, ID, Filename, Alt, FolderID})` — metadata only; alt languages validated against the space; folder must exist in space.
  - `Delete(ctx, spaceID, id)` — soft delete in tx + event; post-commit best-effort `BlobStore.Delete`.
  - `Get`, `List(ListQuery{SpaceID, FolderID*, RootsOnly, ContentTypePrefix, Search, Page, PerPage})` (bounds 1–100).
  - Folder CRUD: create/rename/re-parent (cycle check via parent-chain walk), delete only when empty (assets + subfolders → 409).
- `internal/adapters/postgres/assets.go`, `assetfolders.go`: repos; every query space-scoped; `deleted_at IS NULL` on all asset reads; ILIKE search with LIKE-escaping; `StorageKey()` helper = `spaceID/assetID/filename`.
- Unit tests: upload sniffing/allowlist/dimension extraction (use tiny real png/jpeg byte fixtures), filename sanitization integration, folder cycle rejection, delete-nonempty-folder 409, alt language veto, hook veto prevents storage put.

## Verify
- `go test ./...` green. Commit: `task 03: asset use cases, repos`.

## Security constraints (from security-review.md)
- Dimension-sniff buffer capped at 1 MiB; inconclusive `DecodeConfig` → null dimensions; never buffer the full upload in memory. [A6]
- `StorageKey()` is the only key-construction point (server UUIDs + sanitized filename); unit-tested with hostile filenames. [A14]
- One shared not-deleted lookup path feeds both raw and transformed delivery (cannot diverge on soft-delete filtering). [A15]
- Event payloads exactly `{space_id, asset_id, filename, content_type}`; audit subscriber metadata-only. [A21]
- Hook chain runs before `BlobStore.Put`; veto prevents the storage write (tested). [A21]
