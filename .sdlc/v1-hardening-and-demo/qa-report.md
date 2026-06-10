# QA report — v1-hardening-and-demo (run 8)

## Verdict: PASS (gates v1.0.0)

Release-gate QA in two parts: the implementer's verification (suites, e2e, limiter math, load smoke — all green, recorded in task 09) plus the compose-stack validation below. One mid-run agent loss to an API outage; resumed without loss of evidence.

## Compose stack results

All four images build (cms 25 MB non-root, studio/demo/docs ~237 MB standalone); `EDIGO_ROOT_TOKEN` required via env pass-through; cms healthy before dependents; bootstrap ran (admin user via env password — not printed; seed; preview target; `.env.demo` written).

| Probe | Actual | Result |
|---|---|---|
| :8080/healthz | 200 | PASS |
| cms logs | `janitor enabled interval_minutes=60 outbox_days=7 delivery_days=30 keep_saves=50` | PASS |
| :3000 | 200, exactly one `h1` ("Content, your way"), srcSet present | PASS |
| :3000/?lang=de | "Content, wie du ihn willst" | PASS |
| :3000/blog | 200, 2 posts | PASS |
| :3000/does-not-exist | 404 | PASS |
| :3001 + /api/openapi + /openapi.yaml | 200 / 200 / 200 | PASS |
| :3002 login through the compose proxy (admin@edigo.local) | 200 — proves the build-arg heal end-to-end | PASS |
| :3002 GET /mgmt/v1/spaces (authed) | demo-site listed; fresh unauthed session → 401 | PASS |
| demo space preview_targets | configured by bootstrap (template → :3000 preview route) | PASS |
| Rate limit in compose (16×300 burst) | 796 rps attempted, 114 pass ≈ 100 burst + refill, 186 × 429 | PASS |

Teardown: app services stopped, dev infra restored, `.env.demo` left (gitignored).

## Security gates

R10 (.env.demo gitignored) ✓ · R11 (postgres/minio loopback-only in resolved config; only app ports public) ✓ · R13 (cms runs as `edigo`) ✓ · R15 (compose files: `${VAR}` interpolation only, root token `:?`-required, no literals) ✓ · R16 (openapi examples: placeholders only) ✓ · B17 (zero dangerouslySetInnerHTML across web/*) ✓. R1/R2/R4 (limiter), R5–R8 (janitor), R9 (bootstrap password) verified by implementer tests + compose probes above.

## Healing iterations (1 of 3)

1. **Studio proxy rewrites are baked at `next build`** — the compose studio image proxied to localhost instead of `cms:8080`. Heal: `EDIGO_BASE_URL` as a Dockerfile build arg, passed by the full compose; verified functionally (proxy login + authed mgmt calls inside the compose network). Committed post-QA as `cdae845`, together with the limiter-startup-log finding below.

## Findings & backlog

- (Fixed post-QA, `cdae845`) The limiter logged nothing at startup; now logs enabled(rps/burst)/disabled like the janitor.
- (Info) The compose stack shares the dev postgres volume in this environment, so QA saw old test spaces alongside demo-site; fresh deployments start clean.
- (v1.x) The studio image bakes its CMS URL at build time — acceptable as documented; a runtime proxy would be a nicety.

## v1 acceptance statement

The composed product holds together as a v1. One `docker compose up` plus one bootstrap script yields a working headless CMS (non-root, healthchecked, janitor and rate limiter on by default), a studio whose login and management flows work through its own proxy inside the compose network, a docs site serving a clean OpenAPI reference, and a demo site rendering localized, image-optimized, seeded content with a working blog — with the visual-editor preview wiring configured out of the box. Security posture is consistent end to end: interpolated secrets, loopback-bound infra ports, gitignored tokens, no raw HTML injection, and visible throttling at documented defaults. The rough edges found were cosmetic and are fixed or recorded. **v1.0.0 ships.**
