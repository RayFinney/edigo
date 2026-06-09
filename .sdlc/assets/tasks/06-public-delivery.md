# Task 06 — Public asset delivery (raw)

## Deliverables
- `internal/app/assetdelivery/service.go`: `Open(ctx, assetID, filename)` → validates filename matches stored (404 otherwise — stable cache URLs), asset not deleted, returns reader + metadata. NOTE: public endpoint, no space in path; lookup by asset UUID alone but the stored row carries space implicitly.
- `httpapi/assetdelivery.go`: `GET /cdn/v1/assets/{assetId}/{filename}` — **outside** the auth middleware (public). Streams with: stored `Content-Type`, `nosniff`, `Cache-Control: public, max-age=31536000, immutable`, `ETag` (asset id), `Content-Length`; `Content-Disposition: attachment; filename="..."` for svg and anything not on a safe-inline list (raster images, pdf, video, fonts).
- Range requests NOT supported v1 (documented); HEAD supported.
- Integration (S3-gated): upload → GET raw → bytes equal, headers correct; deleted → 404; wrong filename → 404; svg served as attachment.

## Verify
- Full suite green. Commit: `task 06: public asset delivery`.

## Security constraints (from security-review.md)
- Public route registered as exact pattern `GET /cdn/v1/assets/{assetId}/{filename}` on the outer mux, OUTSIDE `withAuth`; the `/cdn/v1/` stories auth wrapper untouched. Regression test: `GET /cdn/v1/stories` without token → 401 still. [A19]
- `{assetId}` UUID-parsed before any use; parse failure → 404 with body identical to unknown-id/wrong-filename/deleted (no oracle, no 500). [A16]
- Response headers: stored `Content-Type` (overriding JSON middleware), `nosniff`, `Content-Security-Policy: default-src 'none'; sandbox`, `Content-Disposition: attachment` for everything off the safe-inline list (raster, pdf, video, fonts) — SVG always attachment. [A5, A20]
- Error paths emit JSON via the existing `writeError` (asset content-type never decorates an error body); storage failures → generic 500, never MinIO XML. [A20, T15]
