# Security review — v1-hardening-and-demo (run 8)

Release-run STRIDE review focused on what run 8 ADDS; all prior series (T/A/U/W/B/S/V) carry unchanged. Threat series **R1-R22**. No blockers.

## Threat model

| ID | STRIDE | Threat | Severity | Mitigation |
|----|--------|--------|----------|------------|
| R1 | D | Limiter key-cardinality memory exhaustion (attacker-minted IP keys) | High | Bounded registry: idle-key sweep (or LRU cap); 10k-key test asserts bounded growth. |
| R2 | T | Throttle bypass / mis-keying via X-Forwarded-For | Medium | RemoteAddr host only (consistent with runs 2/3); commented. |
| R3 | I | 429 as bucket oracle | Low | Accepted — IPs/keys are not secrets. |
| R4 | D | Limiter fail-closed outage vs fail-open bypass | Medium | Fail-open on internal errors with WARN; refill timestamps prevent reset-per-request. |
| R5 | T | Janitor prunes publish versions → restore/audit loss | High | Publish versions never pruned by construction; only `save` versions beyond newest-N; regression test. |
| R6 | D | Unbounded DELETEs lock tables | Medium | Chunked deletes (~1000), counts logged per run. |
| R7 | T | `…_DAYS=0` ambiguity (off vs delete-now) | Medium | 0 = off for every knob; config validation; documented. |
| R8 | I/R | Delivery-row purge (30d) discards investigation evidence | Low | Accepted: operational state, tunable; export-before-purge note. |
| R9 | E | Bootstrap admin password in terminal/CI logs | High | Env override (no print) or generated + printed exactly once with clear-history warning. |
| R10 | E | .env.demo tokens on disk world-readable / committed | Medium | Mode 0600 where supported, gitignored, never-commit docs warning. |
| R11 | E | Base compose publishes postgres to all host interfaces | High | Bind 127.0.0.1 in base; full compose publishes app ports (3000-3002, 8080) only — infra stays internal. |
| R12 | S | Dev default credentials shipped | High→Accepted | Dev-only with rotation warnings (existing posture); deployment.md production checklist. |
| R13 | E | Containers run as root | Medium | Go image gains non-root USER; node:alpine images run as non-root `node`; verified via docker inspect. |
| R14 | — | Alpine vs distroless | Low | Alpine accepted for v1 (debuggability); distroless = post-v1. |
| R15 | S | Root token hardcoded in compose | High | `${EDIGO_ROOT_TOKEN}` pass-through only; bootstrap reads env; grep-checked. |
| R16 | I | Realistic example secrets in openapi.yaml | Low | Placeholders only; grep gate in QA. |
| R17 | S | Scalar try-it sends reader-credentialed requests | Low | Disable try-it if config allows, else documented warning. Accepted. |
| R18 | I | Unauthenticated spec route | Low | By design (public API reference, no secrets). Accepted. |
| R19 | T | Demo v2 srcset/transform surface | Low | Unchanged server-side allowlist (A-series). |
| R20 | T | Homemade PNG encoder in seed | Low | Stdlib-only, reviewed; no input parsing. |
| R21 | D | load-smoke misused against third parties | Low | Own-stack-only warning in script + docs. |
| R22 | R | Unsigned local tag | Low | Accepted; no push without user; signing post-v1. |

## Constraints per task
(appended to the task files: 01 → R1/R2/R4; 02 → R5/R6/R7/R8; 05 → R16/R17/R18; 06 → R9/R10/R11/R13/R15; 08 → R21 + production checklist; 09 → QA gates + R22. Tasks 03/04/07 introduce no new threats — prior series apply.)

## Accepted risks
R3, R8, R12 (dev defaults + checklist), R14, R17, R18, R19, R20, R21 (documented), R22.

## Blockers
**None.** R1/R4/R5/R6/R9/R11/R13/R15/R16 are gated by concrete task constraints.

## QA gates (summary)
Limiter: bucket math, key isolation, burst→429+Retry-After, bounded registry, fail-open. Janitor: publish-version guarantee, chunked counts, 0=off. Compose: full boot + bootstrap secret handling + non-root images + no hardcoded root token. OpenAPI: valid 3.0, all routes, no example secrets. Load smoke: local only, numbers reported. All existing suites green (regression gate for every prior series).
