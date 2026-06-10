# QA Report — webhooks-plugin-runtime

QA agent run: 2026-06-10, live stack + Node 22. Verdict **PASS WITH NOTES** → notes closed same-session → final **PASS**.

## Test Execution
- plugin-host: 8/8 node tests (build + node --test --test-force-exit).
- Go: short suite 25 packages green; full suite green; integration **26/26, 0 skips** including the cross-language `TestSlugGuardPluginEndToEnd` (real Node plugin: remote-hook veto + signed webhook receipt).
- **Healing iterations: 1 — a real security-contract catch**: production wiring registered the remote-hook dispatcher *before* compile-time hooks, inverting the documented/reviewed W21 ordering (the harness had it right, so tests masked it). Fixed in `cmd/edigo/main.go`; suite re-verified.

## Smoke Test (binary on :8094)
All green: both W14 startup WARNs with flags on / absent without; secret-once + secret-free GET; live receiver got a signed `story.published` POST (HMAC recomputed in node → match); fail-closed remote hook on a dead port → 422 "extension unavailable", recovery after delete; http:// registration without the flag → 422 with the scheme message.

## Security Constraints
**23/24 VERIFIED, W6 PARTIAL** (missing cross-space retarget regression test) — full evidence table in the agent transcript. W21 verified after the heal.

## Findings → disposition
1. W21 ordering inversion → **HEALED in-run**.
2. W6 missing regression test → **CLOSED post-run**: `TestRemoteHookCrossSpaceRetarget` — hostile hook swaps `ParentID` to another space's folder; tenancy-by-query rejects, story untouched.
3. Rune-splitting truncation in veto/error sanitizers → **FIXED post-run** (rune-boundary cuts, DEL stripped, dead clause removed).
4. Chain-consistency wart (rejected mutation visible to later hooks' payloads on fail-open rebuild failure) → backlog (allowlist-bound, not a security hole).
5. Enqueue fan-out partial-failure duplicates on bus retry → informational (consistent with documented at-least-once; receivers de-dupe on envelope id).

## Unresolved Issues
None blocking. Backlog: finding 4; delivery-row retention purge (W18, accepted).

## Verdict
**PASS** — both extension surfaces verified end-to-end including a real cross-language plugin; all W1–W24 constraints now verified.
