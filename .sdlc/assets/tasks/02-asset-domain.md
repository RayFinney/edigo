# Task 02 — Asset domain & migration

## Deliverables
- `internal/domain/asset/asset.go`: `Asset` + `Folder` entities (fields per FR2), `Validate()` for both.
  - `SanitizeFilename(string) string`: strip path components, map disallowed runes to `-`, collapse, enforce non-empty + max 200 chars, preserve extension. Pure function, exhaustively tested (`..`, `/`, `\`, unicode, control chars, empty, dot-only).
  - Content-type allowlist: `AllowedContentTypes` map + `ExtensionMatches(contentType, filename) bool` (e.g. image/jpeg ↔ .jpg/.jpeg). `IsImage(contentType)`, `Transformable(contentType)` (raster images only — svg excluded).
  - `Alt map[string]string` validated against declared language codes (caller passes allowed set).
- `internal/domain/event/events.go`: `AssetUploaded/Updated/Deleted` (payload: space, id, filename, content_type).
- `app/hooknames.go`: `asset.upload`, `asset.update`, `asset.delete`, `assetfolder.create/update/delete`.
- Migration `0007_assets`: `asset_folders` (id, space_id FK RESTRICT, parent_id self-FK, name, timestamps; unique (space_id, parent_id, name) NULLS NOT DISTINCT), `assets` (id, space_id FK RESTRICT, folder_id FK SET NULL, filename, content_type, size_bytes, width, height, alt jsonb, timestamps, deleted_at; indexes: (space_id, folder_id), (space_id, content_type), filename trigram? no — plain index, ILIKE scan acceptable v1).

## Verify
- Unit: sanitization table, allowlist/extension matching, alt language validation, folder name rules.
- Commit: `task 02: asset domain, events, migration 0007`.

## Security constraints (from security-review.md)
- `SanitizeFilename` MUST reject (not pass through) names empty after sanitization, dot-only, or dot-leading; max 200 chars; result charset exactly `[A-Za-z0-9._-]`; tests assert rejection for `..`, `...`, `.env` and that quotes/`@`/`%`/path separators cannot survive. [A3, A14]
- Stored `content_type` MUST derive from the extension allowlist, cross-checked against the sniffed type with parameters stripped; mismatch → 422; client part header never stored or trusted. [A4]
- `Transformable()` MUST exclude SVG (raster only). [A4]
- `AllowedContentTypes` MUST NOT contain `text/html`/`application/xhtml+xml` without a new security review. [A4]
