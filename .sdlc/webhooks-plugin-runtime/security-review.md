# Security Review — webhooks-plugin-runtime

Reviewer: security agent (read-only), 2026-06-10. Threats W1–W24 (continues T/A/U series). First outbound-HTTP surface + first remote influence over command execution. Constraints appended to task files; binding.

## Threat Model (condensed — full table in agent transcript)

| # | Threat | Sev | Mitigation (task) |
|---|---|---|---|
| W1 | DNS-rebinding TOCTOU between resolve-check and dial | **High** | Resolve inside DialContext, check every IP, dial the vetted IP literal (03) |
| W2 | Guard range gaps: v4-mapped v6, NAT64, CGNAT, 192.0.0.0/24, fec0::/10 | **High** | netip.Unmap + explicit veto set incl. 64:ff9b::/96, 100.64.0.0/10; table tests (03) |
| W3 | ProxyFromEnvironment bypasses the dial guard | Med | Guarded transport sets Proxy: nil (03) |
| W4 | asset.upload cmd carries io.Reader — JSON round-trip leaks/destroys | **High** | Drop asset.upload from the allowlist v1 (01, 04) |
| W5 | Pin-denylist fragile; unknown response keys survive merge | **High** | Default-deny merge: per-cmd-type allowlist of mutable fields; Publish/Unpublish/Delete = empty (04) |
| W6 | Within-space id retarget (ParentID/ContentTypeID/FolderID) cross-space | Med | T5 tenancy-by-query + regression test (04, 05) |
| W7 | Unbounded hooks × 5s > 30s WriteTimeout | Med | ≤5 enabled hooks per (space, point); one budget ctx for the chain (01, 02, 04) |
| W8 | Unbounded response bodies → OOM | Med | LimitReader: 1 MiB hook responses, 4 KiB webhook reads (03, 04) |
| W9 | Inflight reclaim race / late-write stomp | Med | Reclaim window ≥ 5 min; CAS updates WHERE status='inflight' (02, 03) |
| W10 | Replayable signed bodies at receiver | Low-Med | Signed body carries id+occurred_at; docs/host: de-dupe + freshness (06, 07) |
| W11 | Dispatch on unsigned headers | Low | Host dispatches on verified body's type; header = path select only (06) |
| W12 | Veto message injection | Low | Sanitize before 422 AND logs (04) |
| W13 | Secrets plaintext at rest / leak paths | Med | ACCEPTED at rest; one-time exposure, no DTO/log/event paths, rotate endpoint, send-time secret read (01, 02) |
| W14 | ALLOW_HTTP/PRIVATE flags silently on; registration-only checks | Med | Default false + startup WARN; scheme+guard re-checked at send time (01, 03) |
| W15 | Cross-tenant IDOR on delivery/webhook ids | High-if | Deliveries via subscription join WHERE space; 403 matrix (02, 05) |
| W16 | user.* leak through webhooks | Low | SpaceScopedTypes excludes user.*; empty-SpaceID enqueues nothing; tests (01, 03) |
| W17 | Space delete vs new RESTRICT FKs → 500 | Low | Delete subs+hooks in-tx (01, 02) |
| W18 | Delivery/dead-letter retention unbounded | Low | ACCEPTED; payload excluded from list DTO; documented (02, 07) |
| W19 | Worker as third-party DDoS cannon | Low | Backoff+dead caps; ≤20 subscriptions/space (02) |
| W20 | Fail-open bypass by DoSing the receiver | Low-Med | Docs: closed for enforcement; WARN on skip (04, 07) |
| W21 | Compile-time hooks run first; remote mutations bypass them | Low | ACCEPTED; domain validation is the backstop; documented (04, 07) |
| W22 | Host signature compare: throw-oracle / string compare | Med | Digest-buffer compare, length-check pre-timingSafeEqual, fail-closed ctor (06) |
| W23 | Host unbounded body / bare exposure | Med | 1 MiB cap, 405 non-POST, localhost/TLS posture docs (06, 07) |
| W24 | Receiver bytes into logs/API | Low | Truncate + strip control chars before persist (03) |

## Constraints by Task
Appended to `.sdlc/webhooks-plugin-runtime/tasks/NN-*.md`.

## Accepted Risks
Secrets plaintext at rest (HMAC requires raw; compensated); no timestamp in signature (GitHub parity; body carries id+occurred_at); ALLOW_PRIVATE turns hooks into an internal-network oracle for space.manage (conscious opt-in, WARN); no public-port restrictions (industry parity); unbounded delivery retention (mirrors T21); compile-time-first ordering; fail-open DoS-bypass (self-harm, documented); space.manage transitivity now includes data exfiltration + command-mutating hooks (U15 redux — re-document loudly).

## Blockers
None — W1/W2/W4/W5 gated by task constraints.

## What the Plan Already Gets Right
Dial-time guard posture stated up front; redirects refused; one guarded client for both surfaces; PublishCmd fully pinned; allowlist excludes privilege-bearing lifecycles; URLs/secrets out of event payloads; secret-once + send-time secret reads; veto sanitization; forwarder-pattern DB queue with HTTP outside the claim tx; user.* excluded; domain-validation-after-chain backstop; zero-dep fail-safe plugin host.
