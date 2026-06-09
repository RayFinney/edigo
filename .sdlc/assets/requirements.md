# Requirements — assets (run 2)

Scope per ROADMAP.md run 2. PO decisions made without interactive discovery (user authorized autonomous run); each decision states its rationale so it can be challenged in review.

## PO decisions

| Decision | Choice | Rationale |
|---|---|---|
| Upload path | **Proxied multipart** through the Go API (not presigned URLs) | Keeps auth/eventing/validation in one place; no MinIO exposure to clients; presigned can come later behind the same port |
| Upload size cap | Per-route limit, default 100 MiB (`EDIGO_MAX_ASSET_BYTES`); global 5 MiB body cap continues to govern JSON routes | Assets are legitimately large; JSON is not |
| Asset folders | Own table (`asset_folders`: id, space_id, parent_id, name) — organizational only, no slugs/full_slug | Asset folders don't address content; reusing the story tree machinery would buy nothing and cost slug semantics |
| Asset field value | The asset **UUID string**; existence-validated at content save; **never rewritten** in delivery responses | Keeps delivery schema-independent (same principle as i18n resolution); frontends/SDK build URLs from the UUID |
| Asset binary URL | `GET /cdn/v1/assets/{id}/{filename}` — **public, no token** (Storyblok model); UUIDs are unguessable; soft-deleted → 404 | Public websites hotlink assets; token-gating images breaks the consuming-frontend story. Risk goes to security review |
| Image engine | **imgproxy** compose sidecar; Go validates/caps params, builds **signed** imgproxy URLs (HMAC key+salt via env), streams the response | Battle-tested, libvips-fast, AVIF/WebP native; signing means only the CMS can request transforms |
| Alt text | `alt` as per-language map (`{"en": "...", "de": "..."}`), keys validated against space languages | i18n requirement from run 1 carries through |
| Dimensions | Extracted server-side for image/png, image/jpeg, image/gif via stdlib decoders (config only — no full decode); other types: null | No new deps for marginal formats |
| Events / hooks | `asset.uploaded`, `asset.updated`, `asset.deleted` events (slim payloads); hook points `asset.upload`, `asset.update`, `asset.delete` | Same contract style as run 1; folder ops emit no events (organizational) |

## Functional requirements

### FR1 — Storage port
`BlobStore` port in app layer: `Put(ctx, key, contentType, size, r io.Reader)`, `Get(ctx, key) (io.ReadCloser, error)`, `Delete(ctx, key)`. Adapter: S3-compatible via minio-go; bucket from env; MinIO service in docker-compose. Keys: `<space_id>/<asset_id>/<filename>` (filename sanitized).

### FR2 — Asset entity & folders
- `Asset{ID, SpaceID, FolderID *, Filename, ContentType, SizeBytes, Width/Height *, Alt map[lang]string, CreatedAt, UpdatedAt, DeletedAt *}`.
- Filename sanitized to `[A-Za-z0-9._-]` (path separators, `..`, control chars impossible); must keep an extension consistent with detected content type.
- Content type **sniffed server-side** (`http.DetectContentType` + extension allowlist), never trusted from the client. Allowlist v1: images (png, jpeg, gif, webp, svg, avif), pdf, plain text/csv, mp4, webm, woff2, zip. SVG is allowed but delivery serves it with `Content-Disposition: attachment` + `nosniff` (stored-XSS guard).
- Folders: CRUD, rename, re-parent; cycle-safe (parent must not be in own subtree); delete only when empty (409 otherwise).
- Soft delete for assets; binary removed from storage on delete (best-effort, after commit).

### FR3 — Management API
Under existing space-scoped auth (`requireSpaceManage`):
- `POST /mgmt/v1/spaces/{id}/assets` — multipart (`file` + optional `folder_id`); returns asset DTO.
- `GET /mgmt/v1/spaces/{id}/assets` — list: `?folder=`, `?content_type=` (prefix match e.g. `image/`), `?search=` (filename ILIKE, escaped), pagination (cap 100).
- `GET/PUT/DELETE .../assets/{assetId}` — PUT updates filename(sanitized)/alt/folder only, never the binary (re-upload = new asset).
- `POST/GET/PUT/DELETE .../asset-folders[...]`.

### FR4 — Asset references in content
`asset`-type fields hold an asset UUID. On story save (draft and publish), every asset field value must reference an existing, non-deleted asset **in the same space** (422 otherwise). Asset deletion does NOT cascade to content (dangling references degrade to 404 images — documented; reference counting deferred).

### FR5 — Public delivery & image optimization
- `GET /cdn/v1/assets/{id}/{filename}` (filename must match the stored one — stable cache URL): streams the binary. Public. Headers: `Content-Type` (stored), `X-Content-Type-Options: nosniff`, `Cache-Control: public, max-age=31536000, immutable`, `Content-Disposition: attachment` for svg/unknown.
- Image variants via query params, images only: `w`, `h` (1–4000), `fit` ∈ {cover, contain, fill}, `q` (1–100), `format` ∈ {webp, avif, jpeg, png, auto}. `auto` = best format negotiated from the request `Accept` header. Unknown params → 422 (allowlist, not ignore).
- Implementation: Go validates params → builds HMAC-signed imgproxy URL (source = s3://bucket/key) → streams imgproxy's response with the same long-cache headers. imgproxy is never directly reachable by clients (compose-internal). Non-image assets with transform params → 422.
- Soft-deleted asset → 404 (both raw and transformed).

### FR6 — Events & hooks
Events with slim payloads `{space_id, asset_id, filename, content_type}`; hook points receive structured cmds (UploadCmd etc.). Audit subscriber covers the new types.

### FR7 — Docs bootstrap
`docs/` at repo root (plain MDX-compatible markdown until run 5's docs app): `index`, `getting-started`, `configuration`, `content-model`, `i18n`, `api/management`, `api/delivery`, `extending` (hooks/events/webhook-outlook), `assets` (upload, folders, image optimization params). Content must be accurate to the implemented system, not aspirational.

## Non-functional
- NFR1 (arch boundaries), NFR2 (tx + outbox), NFR4 (structured errors) carry over from run 1 unchanged.
- Upload streams to storage (no full buffering beyond what content-sniffing needs — 512 bytes + image config decode via `io.TeeReader`/temp strategy; pragmatic: buffer to temp file if needed, document).
- Integration tests: gated on `EDIGO_TEST_DATABASE_URL` (+ MinIO/imgproxy from compose via `EDIGO_TEST_S3_*` / `EDIGO_TEST_IMGPROXY_*`); skip cleanly when absent.
- New deps: `minio-go/v7` only (imgproxy is infra, not a library).

## Out of scope (this run)
Reference counting / in-use protection, presigned direct uploads, video transcoding, focal-point cropping, asset versioning, per-asset tokens/private assets, imgproxy presets, studio UI (run 6).
