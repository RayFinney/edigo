# Security Review — users-rbac

Reviewer: security agent (read-only), 2026-06-10. Threats U1–U24 (continues T1–T26, A1–A22). First human-credential surface; constraints binding. Full threat table below; per-task constraints appended to task files.

## Threat Model (condensed — severity ≥ Medium and all High)

| # | Threat | Sev | Mitigation (task) |
|---|---|---|---|
| U1 | Argon2 memory DoS via parallel logins (64 MiB/verify, throttle counts failures not concurrency) | **High** | Global semaphore (4) around every argon2 op incl. dummy path (02) |
| U2 | Unbounded password length → hash amplification | Med | 512-byte cap on all paths; over-cap login → uniform 401 unhashed (01, 02) |
| U3 | Login timing oracle (dummy params differ / disabled-before-verify) | Med | DummyHash with prod params; verify-then-disabled; subtle compare (01, 02) |
| U4 | Throttle-as-oracle (counts/429 differing by account existence) | Med | Throttle before load; both keys increment on every failure; byte-identical 429 (02) |
| U5 | Throttle map exhaustion via attacker-chosen keys | Med | Hard entry cap + evict-oldest; keys = SHA-256 of email/IP; never logged (02) |
| U6 | XFF spoofing / NAT lockout on the IP key | Med | RemoteAddr only, XFF never consulted; email key primary; documented (02, 08) |
| U7 | Session fixation | High | Fresh crypto-rand token per login; inbound cookie never read at login (02) |
| U8 | Session token leak (logs/DB) | High | SHA-256 at rest; raw only in Set-Cookie; cookie headers never logged (02, 03) |
| U9 | INSECURE_COOKIES left on in prod | Med | Default false + startup WARN; HttpOnly/Lax/Path=/ always; no Domain attr (03, 04) |
| U10 | Expired session usable | High | Expiry at the single Validate chokepoint, injected clock; expired → delete+401 (02) |
| U11 | CSRF exemption keyed wrong; login CSRF via text/plain | **High** | Exemption keyed on how the principal authenticated; invalid bearer 401s without cookie fallback; login requires Content-Type: application/json; constant-time compare (03, 04) |
| U12 | Outer-mux login mount de-authenticates siblings (A19 redux) | High | Exact `POST /mgmt/v1/auth/login` only; 401 regressions for me/logout/password (04) |
| U13 | Session cookie honored on /cdn/v1 | Med | Cookie fallback in mgmt wrapper only; delivery stays bearer-only + test (03, 07) |
| U14 | Principal-in-ctx fail-open (missing guard / unresolved membership) | **High** | Zero-value Principal denies; user-kind with nil Role → ErrForbidden; route-coverage matrix test (03, 05, 07) |
| U15 | space.manage transitively total (self-role-edit, token minting) | Low | Accept + document loudly (08) |
| U16 | Cross-tenant role_id in membership | High | Role loaded WHERE id AND space_id; uniform failure (02) |
| U17 | is_admin escalation via self/password endpoints; stale privileges | High | is_admin only on admin Update DTO; per-request user join (instant demote/disable) (02, 04) |
| U18 | Prefix edge cases (blog vs blog-x; move/create ends) | Med | Segment-boundary matching; targets = resulting full_slug; move checks both ends (01, 05) |
| U19 | Reads not prefix/type-scoped (incl. single GET + versions) | Med | ACCEPTED; docs must say scoping confines writes/publishes NOT reads; cheap single-GET check recommended (05, 08) |
| U20 | Folder ops bypass type filter within scope | Low | Accept + cookbook note (08) |
| U21 | Admin SetPassword leaves attacker sessions alive | Med | SetPassword deletes ALL target sessions (02) |
| U22 | ChangeOwnPassword as unthrottled brute-force oracle | Low-Med | Failures counted in throttle under user-id key (02) |
| U23 | PII (emails) in events/audit/logs/throttle | Med | Ids only everywhere; no email in any event struct (01, 02, 04, 06) |
| U24 | Hostile PHC string → OOM; actor spoofing | Low | Bound parsed params (m≤256MiB, t≤16, p≤8, keyLen=32, v=19); actor server-side only (01, 06) |

Housekeeping: space delete must remove roles/memberships in-tx or map FK→409; deleted user's live session must 401 (FK cascade + test).

## Constraints by Task
Appended verbatim to `.sdlc/users-rbac/tasks/NN-*.md`.

## Accepted Risks
Distributed spraying (revisit before managed hosting); proxy/NAT throttle granularity; reads unscoped (U19, documented); space.manage transitivity; folder/type-filter bypass; fixed 7d TTL no idle timeout/rotation; CSRF token plaintext on session row (useless without hashed cookie token); no reset flow/MFA/SSO; session rows persist to TTL. Run-1/2 risks carry over; run-1's "no rate limiting" is partially retired by the login throttle.

## Blockers
None — U1, U11, U12, U14 gated by precise task constraints.

## What the Plan Already Gets Right
PHC-parameterized argon2id; session hygiene mirroring token conventions; fixation closed by construction; uniform-401 design correct end-to-end; synchronizer-token CSRF with principled bearer exemption; double-keyed fail-safe throttle; per-request user join (instant demotion); fine checks in the use case after load; fail-closed CheckContent; cross-space role binding pre-empted; id-only events; hard delete with cascades; current-password + session invalidation on change; limitation declared up front; machine-credential regression gate.
