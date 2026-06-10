# QA Report — users-rbac

QA agent run: 2026-06-10, live stack (Postgres + MinIO + imgproxy). Verdict **PASS WITH NOTES** → actionable notes closed same-session → final **PASS**.

## Test Execution
- Short suite: 24 packages green. Full suite with complete env: all green; integration **20/20, 0 skips** (auth lifecycle, throttle uniformity, RBAC matrix included).
- **Healing iterations: 1 — a real catch.** Version reads (`ListVersions`/`GetVersion`) only had the coarse route guard, contradicting docs and the U19 hardening intent: an out-of-scope member could read any story's version history. Healed by routing both through the scope-checked `Service.Get`, with in-scope/out-of-scope regression tests added. Enforcement strengthened; no assertion weakened.

## Smoke Test (binary on :8093)
All green: insecure-cookie startup WARN observed; cookie `HttpOnly; SameSite=Lax; Path=/`, no Domain, Secure correctly dropped under the dev flag; login → me → CSRF-missing 403 → CSRF-correct 201; story version `created_by` = exact `user:<id>`; byte-identical 401s for wrong-password vs unknown-email; session cookie on `/cdn/v1` → 401; logout → me 401.

## Security Constraints
**All U1–U24 VERIFIED** with file/test evidence (full table in agent transcript). U19 verified after the heal. U1 and U14 carried asterisks, both resolved post-run (see disposition).

## Findings → disposition
1. Version-read scope gap → **HEALED in-run** (regression-tested).
2. One-time DummyHash generation ran ungated → **FIXED post-run**: pre-warmed sequentially in `session.NewService`.
3. `/auth/me` returned only `{id, is_admin}` → **FIXED post-run**: full user DTO loaded.
4. Route-coverage matrix test is representative, not literal → **backlog** (structural guarantee: single `withAuth` wrapper + fail-closed guards; literal route-table test queued for hardening run).
5. Instance admins can't list spaces (root-only) yet bypass RBAC inside any space → **product decision queued for run 6 PO** (studio needs admin space discovery anyway).

## Unresolved Issues
None blocking. Backlog: findings 4–5. Accepted risks per security review stand (list responses unfiltered, space.manage transitivity, distributed spraying, fixed TTL, no reset/MFA).

## Verdict
**PASS** — the full human-credential surface (argon2id, sessions, CSRF, throttling, RBAC with subtree/type scoping, actor attribution) verified end-to-end; run-1/2 machine-credential suites untouched and green.
