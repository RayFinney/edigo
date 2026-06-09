# Security Review — content-core

Reviewed: `requirements.md`, `tasks/00-context.md`, `tasks/01`–`08` (pre-implementation review; no source code exists yet). Reviewer: security-reviewer agent (read-only), 2026-06-09. Constraints below have been appended to the corresponding task files and are binding for the implementation phase.

## Threat Model

| # | Threat | STRIDE | Severity | Mitigation | Task |
|---|--------|--------|----------|------------|------|
| T1 | Root token compared non-constant-time or guessable (short/low-entropy env value) grants full multi-tenant control | Spoofing / EoP | High | Constant-time compare made concrete: compare `sha256(presented)` vs `sha256(EDIGO_ROOT_TOKEN)` via `crypto/subtle.ConstantTimeCompare` (hash-first also hides length). Config rejects `EDIGO_ROOT_TOKEN` shorter than 32 chars, fail-fast at startup. | 01, 02 |
| T2 | API tokens generated with non-cryptographic randomness (`math/rand`) are predictable | Spoofing | Critical if it happens; mitigated trivially | Production `TokenSource` MUST read 32 bytes from `crypto/rand` (interface takes an `io.Reader`, wired to `crypto/rand.Reader` in main; fakes only in tests). | 02 |
| T3 | Raw token / `Authorization` header leaks into logs (middleware, error paths, audit subscriber) | Info disclosure | High | Logging middleware never logs headers / redacts `Authorization`. Raw token appears only in the `CreateToken` response; never in outbox, events, or slog. No `TokenCreated` domain event exists — keep it that way. | 01, 02, 06 |
| T4 | Token lookup timing side channel on hash equality | Info disclosure | Low | Lookup by indexed SHA-256 hash is acceptable: timing cannot invert SHA-256. Document rationale; no extra work. | 02 |
| T5 | Cross-tenant IDOR: entity ID from space A used with space B token | EoP / Tampering | High | Mitigated by construction (middleware + `space_id` in every query). Hardened: every single-row query is `WHERE id = $1 AND space_id = $2` — never load-by-id-then-check in Go. Wrong-space → 403 uniformly. | 02–05, 08 |
| T6 | Recursive CTE for folder-move updates descendants across spaces if `space_id` omitted | Tampering | High | CTE carries `space_id` in both anchor and recursive terms. Integration test: identical trees in two spaces; move in A leaves B untouched. | 04 |
| T7 | Draft content leaks through Delivery API (`version=published` serializing the draft column, or published-only token reading drafts) | Info disclosure | High | Token side already planned (403 + test). Column side added: published responses assembled exclusively from `published_content`; test mutates draft post-publish, asserts published response unchanged. | 08 |
| T8 | Soft-deleted stories still served | Info disclosure | High | Every story read query filters `deleted_at IS NULL`. Test: publish → delete → delivery GET → 404. | 04, 08 |
| T9 | `__i18n__` key smuggling / undeclared-language injection via content writes | Info disclosure / Tampering | Medium | Plan mitigates both ends (write validation + strip-on-read). Added: space language codes validated `^[a-z]{2}(-[a-zA-Z]{2})?$` — no `_` possible, so codes can never alter the `__i18n__` key grammar. | 02, 04, 08 |
| T10 | Path traversal / slug forgery in `full_slug` (`..`, `/`, empty segments) | Spoofing / Tampering | Medium | Story/folder slug MUST match `^[a-z0-9-]+$`, non-empty — `full_slug` traversal-free by construction; wildcard route resolves by exact parameterized DB match only. | 04, 08 |
| T11 | Oversized / deeply nested JSONB: memory or stack exhaustion in recursive validation/resolution | DoS | Medium | `http.MaxBytesReader` on write endpoints (5 MiB, env-tunable); max nesting depth 32 in `ValidateContent` and `ResolveLanguage` → 422; boundary tests. | 01, 04, 08 |
| T12 | Stored XSS via richtext/text/link served to consuming frontends | Tampering | Medium — boundary | Headless boundary: edigo serves opaque JSON; escaping is the consumer's job. Edigo's obligations: `Content-Type: application/json` always, `X-Content-Type-Options: nosniff`, never reflect content into HTML errors. Boundary documented in README. `javascript:` link sanitization NOT in v1 — accepted risk. | 01, 08 |
| T13 | `reference`/`asset` fields store arbitrary strings incl. cross-space UUIDs | Info disclosure (future) | Low (v1) | v1 never dereferences references. Validate UUID shape only; record constraint for future resolution: dereference only within `space_id`. | 04 |
| T14 | Slowloris / connection exhaustion on stdlib server | DoS | Medium | `http.Server` sets `ReadHeaderTimeout` (≤5s), `ReadTimeout`, `WriteTimeout`, `IdleTimeout`. | 01 |
| T15 | Internal error details (pgx errors, traces) leak via API | Info disclosure | Medium | `errors.go` maps only known domain sentinels; everything else → generic 500 `{"error":"internal"}` + server-side slog with request id. Unit test on unknown-error path. | 01 |
| T16 | SQL injection via pagination/filter params | Tampering | Medium (Low given conventions) | Binding rule: no `fmt.Sprintf` of request-derived values into SQL; ints bounds-checked (`page>=1`, `1<=per_page<=100`); `starts_with` parameterized with `LIKE` metacharacters escaped. | 04, 08 |
| T17 | Event payloads carry sensitive data into logs/subscribers | Info disclosure | Medium | Payloads never embed raw tokens or full story content; audit subscriber logs `type, space_id, entity_id, occurred_at` only — never `Payload`. | 06 |
| T18 | Event silently dropped after 5 retries | Repudiation / DoS | Low | Drop logged at `ERROR` with event id + type (recoverable from outbox/versions). Otherwise ACCEPTED-RISK (explicit v1 decision). | 06 |
| T19 | Hooks (in-process trusted code) can mutate commands incl. `SpaceID`, or veto everything | EoP / Tampering | Low (trusted boundary) | By design: compile-time registration only (planned — credit). Guards: domain validation runs inside the tx after the hook chain; README states hooks run with full trust and must not mutate auth-derived fields. | 07 |
| T20 | After-observer or subscriber panic takes down the process | DoS | Medium | After-observer and bus dispatch `recover()` panics, log, continue. Test: panicking After hook doesn't fail the use case. | 06, 07 |
| T21 | Unbounded `story_versions` / outbox growth | DoS (storage) | Low | Versions: explicit no-retention v1 decision — ACCEPTED-RISK. Outbox: forwarder deletes forwarded rows; growth only if forwarder down (operational). | 05, 06 |
| T22 | No actor attribution on writes/versions | Repudiation | Low | No users in v1 — ACCEPTED-RISK. Future RBAC run: stamp token/user id into versions and envelopes. | — |
| T23 | `EDIGO_DATABASE_URL` (DB password) logged at startup | Info disclosure | Medium | Config struct never logged wholesale; redact `DATABASE_URL` and `ROOT_TOKEN`. | 01 |
| T24 | Client-supplied `X-Request-Id` used for log injection | Tampering (logs) | Low | Sanitize inbound id to `[A-Za-z0-9-]{1,64}` or generate fresh; slog neutralizes newlines. | 01 |
| T25 | Bearer tokens transit plaintext without TLS | Info disclosure | Medium (deployment) | Deploy-behind-TLS posture; README states it. ACCEPTED-RISK at app layer. | 01 |
| T26 | Space deletion races content creation | Tampering / consistency | Low | Emptiness check + token cascade in one transaction; FKs `ON DELETE RESTRICT` as backstop. | 02 |

## Accepted Risks

- **No rate limiting / brute-force throttling.** Out of scope; token space is 32 bytes of `crypto/rand`, online guessing infeasible. Revisit at public CDN exposure; gateway-layer per-token limits in a future run.
- **No token expiry/rotation (incl. root token).** Static tokens are an explicit v1 decision behind a port; the RBAC run replaces them. Operationally mitigated by row-delete revocation + root min-length.
- **No HTML/URL sanitization of richtext/`link`/`asset` values** (stored `javascript:` URLs possible). Headless boundary — consumers render; documented, not implemented.
- **Per-subscriber event loss after 5 retries** (log-and-drop, no poison queue). ERROR log with event id keeps it recoverable.
- **Unbounded `story_versions` retention.** Explicitly documented v1 decision.
- **No actor attribution.** No users in v1; future RBAC run stamps token/user id into versions and envelopes.
- **No TLS in the binary.** Standard deploy-behind-proxy posture; README must say so.
- **Cross-space UUIDs storable in `reference` fields.** Never dereferenced in v1; constraint recorded for the future resolution feature.

## Blockers

None. The two threats that would be Critical if mishandled (T2 predictable tokens, T1 weak root token) have cheap, fully feasible mitigations and are gating constraints on Tasks 01/02, not blockers on the plan.

## What the Plan Already Gets Right (QA must regression-guard these)

1. Tenancy by construction — `space_id` filter in every repo query + middleware path-space vs token-space check, wrong-space → 403 test (Task 02).
2. Constant-time root-token comparison already specified (review only concretized it to `crypto/subtle` over hashes).
3. Token hygiene — SHA-256 at rest, raw shown once, `ListTokens` excludes hashes/raw, revoked → 401 test.
4. Published-only token semantics — `PublishedOnly` + `version=draft` → 403 with test; unpublished → 404 (no draft oracle).
5. `__i18n__` containment at both ends — reserved-name rejection (03), unknown-key/undeclared-language rejection on write (04), strip-all with "no key survives" test on read (08).
6. Unknown-key rejection in content validation — closes content smuggling.
7. Slug character class extended to stories makes `full_slug` traversal-free for free.
8. Outbox in the same transaction with the rollback test — no phantom events leaking state that never existed.
9. Slim event payloads + metadata-only audit logging.
10. Restore routes through `UpdateStory` — snapshots cannot bypass validation or hooks.
11. Hooks: compile-time registration only; validation runs inside the tx after the hook chain.
12. Structured error mapping in one place with correct 401/403/404/409/422.
13. Delivery `per_page` cap of 100 bounds read amplification.
14. Fail-fast config validation — missing root token cannot silently boot an open instance.
