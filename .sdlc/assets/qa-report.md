# QA Report — assets

QA agent run: 2026-06-09, against the live compose stack (Postgres 16, MinIO, imgproxy). Verdict **PASS WITH NOTES** → actionable notes closed in the same session (Addendum) → final **PASS**.

## Test Execution
- Short suite: 176 pass, 0 fail, 17 env-gated skips.
- Full suite (Postgres + MinIO + imgproxy live): all packages ok, **0 fail**; integration **17/17 pass, 0 skips** — including real imgproxy webp conversion + resize-decode verification.
- Healing iterations: **0**. No tests modified, no security assertions touched.

## Smoke Test (binary on :8092, full stack)
healthz 200 → space created → real PNG multipart upload (201, dims extracted) → public URL unauthenticated 200 with `image/png` + immutable cache + CSP sandbox + nosniff → `?w=8&format=webp` 200 `image/webp` (live engine round-trip) → `?sharpen=1` 422 with param detail → `/cdn/v1/stories` without token 401 (A19) → startup with partial imgproxy config fails fast naming only env vars (A13). All PASS.

## Security Constraints
All A1–A22 task constraints **VERIFIED** with file/test evidence (full table in agent transcript). Highlights: A1 route-keyed exemption + lying-content-type regression test; A4 extension-derived types with polyglot rejection; A5 CSP sandbox + SVG attachment confirmed live; A9/A10 signed internal-only imgproxy with `ALLOWED_SOURCES`; A11 generic 502 with drained upstream bodies; A15/A16 shared deleted-404 lookup, no oracle; A17 single-query ExistAll with undifferentiated message; A19 confirmed live. A2 was VERIFIED in code but untested → closed in Addendum.

## Code Review Findings → disposition
1. **minio-go part-buffer ~537 MiB per unknown-size upload** → **FIXED** (Addendum): `PartSize: 16 MiB` pinned in `s3/store.go`.
2. Rename streams the blob through the app inside an open tx → backlog (S3 server-side copy via port extension; rare path).
3. PUT asset update is full-replace, undocumented → **FIXED** (Addendum): documented in `docs/assets.md`.
4. A2 multipart caps untested → **FIXED** (Addendum): integration tests for oversized field part, 11-part flood, unknown part name.
5. HEAD on transforms does a full engine fetch; ETag emitted but If-None-Match unevaluated → backlog (harmless with immutable caching).

## Unresolved Issues
None blocking. Backlog: findings 2 and 5 above. Accepted risks per security review stand (no app-level rate limiting on the public endpoint — revisit before managed hosting; public-by-UUID; stale caches post-delete).

## Addendum (post-QA, same session)
PartSize pin, A2 integration tests, and PUT-semantics doc line applied; full suite re-run against the live stack: **all green** (integration 17+3 scenarios).

## Verdict
**PASS** — full asset pillar verified end-to-end against real Postgres, MinIO, and imgproxy.
