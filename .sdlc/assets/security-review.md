# Security Review — assets

Reviewer: security-reviewer agent (read-only), 2026-06-09. Pre-implementation review of the run-2 plan against shipped run-1 code and conventions. Threat numbering A1–A22 (continues run 1's T1–T26). Constraints appended to task files; binding for implementation.

## Threat Model

| # | Threat | STRIDE | Severity | Mitigation | Task |
|---|--------|--------|----------|------------|------|
| A1 | Content-type-keyed `MaxBody` exemption lets any client strip the 5 MiB cap from JSON routes (multipart header + multi-GB JSON body) | DoS | **High** | Exempt by **route** (upload pattern only), never by content-type; upload handler applies `MaxBytesReader(EDIGO_MAX_ASSET_BYTES)` immediately — no path is ever uncapped. Test: JSON route + multipart content-type + 6 MiB → 413 | 04 |
| A2 | Multipart field-part flooding (huge `folder_id` part, thousands of parts) under the asset-size cap | DoS | Medium | Non-file parts via `io.LimitReader` (1 KiB → 422), part-count cap (10), unknown part names → 422 | 04 |
| A3 | Filename charset still admits `..`, dot-only, dot-leading names — breaks URL/key correspondence via path cleaning | Tampering | Medium | `SanitizeFilename` rejects empty-after-sanitize, dot-only, dot-leading; rejection (not pass-through) asserted in tests | 02 |
| A4 | Content-type spoofing/polyglots: `DetectContentType` can't detect SVG, returns parameterized types; GIF+HTML polyglots pass sniff-only | Tampering | High | Stored type derived **from extension allowlist**, cross-checked vs sniffed (params stripped); mismatch → 422; client part header never trusted; SVG-by-extension OK because delivery forces attachment | 02, 03 |
| A5 | Stored XSS via SVG on the API origin | Tampering | Medium | attachment + nosniff (planned) **plus** `Content-Security-Policy: default-src 'none'; sandbox` on every asset response | 06 |
| A6 | Unbounded buffering for `image.DecodeConfig` (JPEG SOF behind multi-MB EXIF) | DoS | Medium | Dimension-sniff buffer capped at 1 MiB; inconclusive → null dimensions; never full-buffer the upload | 03 |
| A7 | Pixel/animation bombs amplified by imgproxy (decode-for-real path) | DoS | **High** (public trigger) | Compose pins `IMGPROXY_MAX_SRC_RESOLUTION`, `MAX_SRC_FILE_SIZE`, `MAX_ANIMATION_FRAMES`, concurrency cap, timeouts | 01, 07 |
| A8 | Unauthenticated CPU amplification via valid transform-param combinations — public endpoint **changes the run-1 no-rate-limiting calculus** | DoS | **High** | v1 containment: imgproxy concurrency caps bound blast radius; immutable cache headers + `Vary: Accept` make CDN fronting effective; docs mandate CDN/rate-limit posture. Residual → accepted risk, re-flag before managed hosting | 01, 07, 08 |
| A9 | SSRF via imgproxy source URL | SSRF | Low (by construction) | Source built only from DB row (server UUIDs + sanitized filename, charset excludes `@ % /`); `{assetId}` UUID-parsed first; `IMGPROXY_ALLOWED_SOURCES=s3://<bucket>/` | 01, 06, 07 |
| A10 | imgproxy directly reachable or accepting unsigned URLs | EoP | Medium | Internal network only (no published port in default compose; `127.0.0.1` bind only in dev override); signatures mandatory; `IMGPROXY_ALLOW_UNSAFE_URL` never set | 01 |
| A11 | imgproxy error bodies/headers leak bucket/key/internal URLs through the proxy | Info disclosure | Medium | Header allowlist (`Content-Type`, `Content-Length`); upstream non-200 → log internally, generic 502 JSON — never stream upstream error bodies | 07 |
| A12 | MinIO published with default creds | EoP (deploy) | Medium | Non-default creds via env; docs: don't publish MinIO/imgproxy ports in production | 01, 08 |
| A13 | New secrets (S3 secret, imgproxy key/salt) leak via logs/errors | Info disclosure | Medium | Redaction convention extended; key/salt hex-validated ≥16 bytes at startup; partial imgproxy config → fail fast | 01 |
| A14 | Path traversal into S3 keys via filename | Tampering | Low | `StorageKey()` single construction point, server UUIDs + sanitized name; hostile-filename unit tests | 02, 03 |
| A15 | Soft-deleted asset served raw or transformed; cross-tenant reachability | Info disclosure | Medium | One shared not-deleted lookup for raw + transformed; delete → 404 tests on both paths; public-by-UUID is the accepted model | 03, 06, 07 |
| A16 | Asset enumeration / existence oracle on public endpoint | Info disclosure | Low | Crypto-random UUIDs; identical 404 for unknown-id / wrong-filename / deleted / malformed-id (parse failure → 404, never 500) | 06 |
| A17 | Cross-space probing via asset-ref 422 oracle | Info disclosure | Low | Single constant-shape `ExistAll` query; one undifferentiated "unknown asset" message for missing/deleted/cross-space | 05 |
| A18 | Cache poisoning / content confusion (extension aliasing, auto-format without Vary) | Tampering | Medium | Filename-must-match-stored → 404; `Vary: Accept` in auto mode; strict param allowlist | 06, 07 |
| A19 | Public route mounting de-authenticates `/cdn/v1/stories` (shared `/cdn/v1/` auth wrapper) | EoP | **High if it happens** | Public asset route registered as exact pattern on the outer mux, outside `withAuth`; regression test: stories without token → 401 still | 06 |
| A20 | Asset responses inherit `Content-Type: application/json` from global middleware | Tampering | Low | Handler overwrites Content-Type before WriteHeader; exact-header integration test | 06 |
| A21 | Hook/event additions leak data or bypass validation | Info disc. / EoP | Low | Slim payloads (sanitized filename is log-safe); hooks run before `BlobStore.Put`, veto prevents the write (tested) | 03 |
| A22 | Docs inaccuracies as security artifact failure | Info disclosure | Medium | Docs must state the public-asset model, SVG guard, deploy posture, dangling refs, cache-vs-deletion caveat; task-08 verify gate | 08 |

## Constraints by Task

(Appended verbatim to each task file — see `.sdlc/assets/tasks/NN-*.md` "Security constraints" sections.)

## Accepted Risks
- **No app-level rate limiting on the public asset endpoint** — run-1 acceptance was premised on token-gated surfaces; that premise no longer holds (A8). Accepted for self-hosted v1: imgproxy caps bound blast radius to degraded image delivery; CDN fronting is trivially effective with the immutable headers; docs carry the posture. MUST be revisited before any managed/multi-customer hosting.
- **Public-by-UUID asset model** (no per-asset privacy) — explicit PO decision; uploads are world-readable; documented.
- **Stale cached binaries after deletion** up to max-age on downstream caches — documented; no purge in v1.
- **Orphan blobs** (put-before-tx failure, post-commit delete failure) — row is source of truth; WARN-logged.
- **Dangling asset references** after deletion (404 images) — reference counting deferred.
- **PDF inline** — browser viewer sandbox + nosniff + CSP sandbox acceptable.
- **No range requests** — availability/UX only.
- Run-1 accepted risks carry over unchanged.

## Blockers
None. A1 and A19 would be High if implemented naively; both have precise gating constraints on tasks 04/06.

## What the Plan Already Gets Right
Proxied uploads behind space auth; extension-allowlist + sniff cross-check with client type never trusted; SVG neutered via attachment; filename-must-match-stored; single `StorageKey()` construction; signed + internal imgproxy with strict param allowlist; config-only dimension decoding; soft-delete 404 on both paths; space-scoped `ExistAll`; streaming multipart with explicit caps; veto-before-Put hook ordering; fail-fast config posture; docs-verified-against-code gate.
