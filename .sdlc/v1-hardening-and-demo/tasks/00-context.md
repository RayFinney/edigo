# Shared context — v1-hardening-and-demo

Final run. Per-task commits. Order minimizes rebuilds: Go hardening first, then frontend fixes, then OpenAPI/compose/demo, verification last.

## Layout
```
internal/adapters/httpapi/ratelimit.go   # middleware + buckets (task 01)
internal/app/janitor/ + adapters/postgres/janitor.go (task 02)
internal/{app/story,adapters/...}        # backlog fixes (task 03)
packages/bridge, web/studio, web/demo    # frontend fixes (task 04)
docs/api/openapi.yaml + web/docs /api/openapi route (task 05)
Dockerfile, web/*/Dockerfile, docker-compose.full.yml, scripts/bootstrap.mjs (task 06)
web/demo (Tailwind v4 redesign) + seed v2 (task 07)
scripts/load-smoke.mjs + docs/deployment.md + doc updates (task 08)
verification + ROADMAP + tag (task 09)
```

## Conventions
- Config pattern: internal/config/config.go (env parsing with defaults + validation); new vars: EDIGO_RATE_LIMIT_RPS (50), EDIGO_RATE_LIMIT_BURST (100), EDIGO_JANITOR_INTERVAL_MINUTES (60), EDIGO_JANITOR_OUTBOX_DAYS (7), EDIGO_JANITOR_DELIVERY_DAYS (30), EDIGO_JANITOR_KEEP_SAVES (50). 0 disables the feature it gates.
- Rate limiter: golang.org/x/time/rate or hand-rolled bucket (prefer x/time/rate — already an indirect dep? check; else 30-line bucket). Key resolution AFTER auth for /mgmt (principal), BEFORE handler; /cdn assets + stories keyed by token else IP. RemoteAddr host only (no XFF trust — consistent with run 3).
- Janitor queries: outbox `DELETE WHERE dispatched_at IS NOT NULL AND dispatched_at < $1` (check actual column names!), deliveries `status IN ('delivered','dead') AND updated_at < $1`, versions: keep publish actions + newest N saves per story (window function delete).
- Next standalone: add `output: "standalone"` to all three next configs; Dockerfiles copy `.next/standalone` + `.next/static` + `public`.
- Demo Tailwind v4: @tailwindcss/postcss like studio; keep globals minimal; shadcn NOT needed in demo (marketing site, hand-styled).
- Image srcset helper (demo): `assetSrcSet(url, widths=[480,768,1280,1920])` → `${url}?w=${w}&format=auto ${w}w`; sizes attr per layout.
- Seed/bootstrap idempotency: lookup-before-create everywhere; bootstrap admin user email admin@edigo.local (password printed once or accepted via env EDIGO_BOOTSTRAP_ADMIN_PASSWORD).
- Tests: dedicated edigo_test DB for Go integration (env block as before). Playwright e2e exists (web/studio/e2e) — final QA reruns it against demo v2 (the spec uses data-testids + h1; keep those stable in the redesign!).
- PowerShell: env per command; fresh sessions for CSRF negatives; never $home.
- The frozen contracts: bridge protocol v1, delivery API shapes, mgmt API shapes — nothing in this run may break them.

## Task order
01 rate limiting → 02 janitor → 03 Go backlog → 04 frontend backlog → 05 OpenAPI → 06 compose+bootstrap → 07 demo v2 + seed v2 → 08 load-smoke + docs → 09 verification + release. Commit after each.
