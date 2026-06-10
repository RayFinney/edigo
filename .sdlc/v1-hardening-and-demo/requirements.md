# Requirements — v1-hardening-and-demo (run 8)

The release run. Scope per ROADMAP run 8 + the carried backlog, with explicit in/out decisions. **Final QA = the modern demo website built end-to-end through edigo** — if that feels good, v1 ships.

## PO decisions

| Decision | Choice | Rationale |
|---|---|---|
| Rate limiting | **In-memory token-bucket middleware** on /mgmt and /cdn (stories): keyed by principal (token id / user id; client IP for unauthenticated paths incl. /auth/login pre-throttle and public asset delivery), config `EDIGO_RATE_LIMIT_RPS` (default 50) + `EDIGO_RATE_LIMIT_BURST` (default 2×RPS), `0` disables; 429 + `Retry-After: 1`. Single-binary v1 (same posture as edit locks) | "Per-token rate limiting at minimum"; in-memory matches the deployment model; front with a CDN/WAF for distributed limits (documented) |
| Token expiry | **Decision: no automatic expiry in v1.** Tokens are hashes at rest, shown once, revocable with immediate effect; expiry adds rotation ceremony without closing a concrete v1 threat. Documented in users-and-roles + configuration docs as a deliberate decision with the revoke-and-rotate recipe | The roadmap asks for a decision; this is it, recorded |
| Retention janitor | Background goroutine (config-driven, default ON): every `EDIGO_JANITOR_INTERVAL_MINUTES` (60) delete (a) dispatched outbox rows older than 7 days, (b) delivered/dead webhook delivery rows older than 30 days, (c) story versions: keep every `publish` version + the newest 50 `save` versions per story (autosave growth, AR3). All windows configurable; janitor logs counts | Closes outbox/delivery/version retention backlog in one bounded job |
| Go QA backlog | **In**: GetVersion/ListVersions story-liveness check (404 for deleted stories), deep-clone publish snapshot (no aliasing between draft and published content), noop-scaffolding removal + example-hook emptiness check (verify and fix/remove whatever remains). **Out (deferred, documented)**: S3 server-side copy, HEAD-on-transform/304, route-coverage matrix test, dispatcher chain-consistency wart | Quick wins in; the rest costs more than v1 gains |
| Frontend QA backlog | **In**: bridge `document` mouseleave → hover null; studio BlokCard summary via contentValue; remove unused alert-dialog.tsx; client resolver skips empty-string translations (server parity); demo PORT env support. **Out**: WS presence (post-v1), runtime CSP | All sub-hour fixes |
| OpenAPI | Hand-written **OpenAPI 3.0** `docs/api/openapi.yaml` covering every mgmt + delivery route (tags: auth, users, spaces, content-types, stories, assets, tokens, webhooks, remote-hooks, roles-members, locks, delivery) with resource-level schemas (main DTOs typed; deep content JSON as free-form objects). Rendered in web/docs at `/api/openapi` via embedded **Scalar API reference** (script-free fallback: link to raw yaml) — react wrapper if trivial, else `@scalar/api-reference-react` | "OpenAPI document for both APIs embedded in web/docs"; resource-level detail is honest for v1 |
| Full-stack compose | `docker-compose.full.yml` (base infra file stays canonical): adds `cms` (multi-stage Go Dockerfile), `studio`/`docs-site`/`demo` (Next standalone-output Dockerfiles), healthchecks, internal networking (cms talks to postgres/minio/imgproxy by service name). **`scripts/bootstrap.mjs`** (run via `docker compose -f … run bootstrap` or node): waits for cms health, creates admin user + studio role/membership, seeds demo content (seed v2), sets the preview target, prints credentials + URLs once | "Single docker compose up" v1 definition + one-command bootstrap |
| Demo website v2 | Rebuild `web/demo` UI with **Tailwind v4**, modern marketing-site design (sticky header, hero with image + gradient, feature grid, quote/testimonial, CTA band, footer; blog index + posts via a `blog/` folder). **Responsive images**: `<img srcset>` widths (480/768/1280/1920) + `format=auto` through the pipeline. en/de switcher. Components stay SDK-driven and fully editable (visual editor) | The acceptance artifact; replaces run-5's minimal styling, keeps the SDK architecture (server published / draft ClientBridge) |
| Seed v2 | `web/demo/scripts/seed.mjs` extended: types `page`, `hero`, `feature-grid` (+nested `feature`), `quote`, `cta`, `text-section`, `image`; `blog-post` root type; content: home (en/de, all bloks), `blog/` folder + 2 posts (en/de); 3 generated images (hero gradient + 2 covers); preview target set when `--preview-origin` given; still idempotent + localhost-guarded | "Content modeled and entered through the studio" automated faithfully through the same management API the studio uses |
| Load smoke | `scripts/load-smoke.mjs`: N workers × M requests against `/cdn/v1/stories/home` (+ one transform URL), reports total/rps/p50/p95/errors; run in QA, thresholds advisory (report, don't gate) | "Load smoke on the delivery path" |
| Docs completeness | New `docs/deployment.md` (compose-first quickstart, bootstrap, production notes: TLS, credentials, rate limits, janitor, single-instance caveats); getting-started rewritten compose-first; configuration.md gains the new env vars; README refreshed; index reading-guide updated | Every v1 feature documented |
| Release | Update ROADMAP (run 8 shipped, v1 done), final summary; **tag `v1.0.0`** locally (no push) | Output per roadmap |
| Out of scope (recorded) | CRDT/multi-editor, WASM runtime, GraphQL, marketplace, search, CDN layer, sdk-vue, Fumadocs migration, token expiry, S3 copy, 304 on transforms, WS presence | v1 boundary per roadmap + decisions above |

## Functional requirements

**FR1 Rate limiting (Go)** — middleware before route dispatch on /mgmt + /cdn: token bucket per principal key (`token:<id>`, `user:<id>`, `ip:<host>`), config RPS/burst, 0=off, 429 JSON `{"error":"rate_limited"}` + Retry-After; unit tests (bucket math, key isolation) + integration probe (burst then 429).

**FR2 Retention janitor (Go)** — `app/janitor` service with store ports (outbox/deliveries/versions pruning queries in postgres adapter), interval loop wired in main (skippable via interval 0), config + WARN-level run logs; unit test with fakes + integration test (seed old rows via SQL, run once, assert counts).

**FR3 Go backlog fixes** — versions liveness (Get/List on deleted story → 404), publish deep-clone (mutating draft after publish never leaks into published content — regression test), noop scaffolding/example-hook emptiness review.

**FR4 Frontend backlog fixes** — bridge: hover null on `document` mouseleave (+ test where pure logic allows); studio: BlokCard contentValue, alert-dialog removal, resolver empty-string skip (server parity, unit-checkable in bridge? no — keep code-reviewed), demo PORT support (`next start -p ${PORT:-3000}` pattern).

**FR5 OpenAPI** — `docs/api/openapi.yaml` (3.0.x, valid: spot-check with a validator if cheap), all routes, auth schemes (bearer + cookie/CSRF documented), DTO schemas; web/docs route `/api/openapi` embedding Scalar (client component) + sidebar link; raw yaml served/downloadable.

**FR6 Compose** — `Dockerfile` (Go, multi-stage, distroless/alpine), `web/{studio,docs,demo}/Dockerfile` (standalone output → `output: "standalone"` added to next configs), `docker-compose.full.yml` with env wiring + healthchecks, `scripts/bootstrap.mjs`, `.dockerignore`. Boot verified live in QA (build + up + probes).

**FR7 Demo v2** — per PO decision; Tailwind v4; component map: hero, feature_grid/feature, quote, cta, text_section, image, page, blog_post; blog index page component (lists `blog/` published stories via fetchStories), srcset helper for asset URLs; lighthouse-informed basics (alt text from content, semantic landmarks); stays buildable without CMS.

**FR8 Seed v2 + bootstrap** — per PO decision; bootstrap.mjs composes seed + admin/studio setup + preview target; both idempotent.

**FR9 Load smoke** — script + QA execution against the compose or local stack; results in qa-report.

**FR10 Docs + release** — deployment.md, getting-started/configuration/README updates, ROADMAP wrap, v1.0.0 local tag after QA PASS.

## Non-functional
- All existing suites stay green; new Go features unit+integration tested; per-task commits.
- Rate limiter and janitor are fail-open on internal errors (availability over strictness) but fail-closed in accounting (no double refill).
- No breaking API changes; OpenAPI documents what exists.
- Demo v2 keeps `force-dynamic` (no build-time CMS dependency) and the existing preview/bridge security posture (B/S/V constraints).
