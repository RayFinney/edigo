# Task 08 — Documentation bootstrap (docs/)

## Deliverables
Markdown (MDX-compatible: no raw HTML needed) in `docs/`, accurate to the implemented system — verify every endpoint/param/env var against the code while writing:
- `docs/index.md` — what edigo is, architecture overview (hexagonal diagram in ASCII, pillars status table)
- `docs/getting-started.md` — compose up, env vars, first space/token/type/story via curl
- `docs/configuration.md` — every env var (incl. new S3/imgproxy group), defaults, required-ness
- `docs/content-model.md` — spaces, content types (all 11 field types + flags), stories/folders, draft/published, versions
- `docs/i18n.md` — field-level translation, `__i18n__` convention, fallback, `?language=`
- `docs/api/management.md` — full endpoint reference (method, path, body, responses) for spaces, tokens, content-types, stories, versions, assets, asset-folders
- `docs/api/delivery.md` — stories + assets endpoints, version/language params, image transform params table
- `docs/extending.md` — hook points table (from README, expanded with cmd payloads), event catalog, envelope format, retry/drop semantics; webhooks marked "run 4"
- `docs/assets.md` — upload, folders, alt i18n, reference fields, image optimization guide with `format=auto`/srcset example
- README.md: trim to quickstart + link to docs/ (keep security posture section).

## Verify
- Spot-check accuracy: every documented route exists in `httpapi/server.go`; every env var exists in `config.go`. Commit: `task 08: documentation bootstrap`.

## Security constraints (from security-review.md)
- `docs/assets.md` + README MUST state: every uploaded asset is publicly reachable by anyone with its UUID URL (no privacy controls in v1); SVG/unknown types served as attachment by design; deleted assets may persist in downstream caches up to max-age (1 year) — use new filenames for sensitive replacements. [A22]
- `docs/configuration.md` marks `EDIGO_S3_SECRET_KEY`, `EDIGO_IMGPROXY_KEY`, `EDIGO_IMGPROXY_SALT` as secrets (generation: 32 random bytes hex) and documents `EDIGO_MAX_ASSET_BYTES`. [A13]
- Deploy posture: TLS in front; MinIO/imgproxy ports never published in production; `/cdn/v1/assets` fronted by CDN/reverse proxy with rate limits before internet exposure. [A8, A12]
- Dangling-reference behavior documented. [A22]
