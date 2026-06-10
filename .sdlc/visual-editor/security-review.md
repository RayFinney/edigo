# Security review — visual-editor (run 7)

STRIDE review of the plan (FR1-FR10, tasks 01-10). Threat series **V1-V17**. No blockers. B-series (bridge) and S-series (studio) constraints carry over unchanged — the protocol is frozen and the proxy/CSRF model is untouched.

## Threat model

| ID | STRIDE | Threat | Severity | Mitigation |
|----|--------|--------|----------|------------|
| V1 | S/T | Preview-target template = stored-URL injection (javascript:/data: schemes into iframe src / open-in-tab) | High | Domain validation: template parses as URL, scheme ∈ {http, https}, contains `{slug}`, length ≤500; prefix `^[a-z0-9-/]*$` ≤100; ≤20 targets. Studio renders the resolved URL only as iframe src / href attributes. |
| V2 | T | `{slug}` substitution breaks the URL | Medium | Slugs are server-validated `[a-z0-9-/]`; literal string replacement (no regex/eval); home → empty path; resolver unit-checked. |
| V3 | I | Preview secret lives in the template: member-readable config, iframe URL, open-in-tab history | Medium | Accepted (AR1): gates draft viewing only; members already hold content.read. Documented + secret-less-preview recommendation. |
| V4 | E | iframe sandbox model: `allow-scripts allow-same-origin allow-forms` | Medium | allow-same-origin is required for the frame's own draft cookie — sandbox is not the boundary; the **origin boundary** is: the frame is cross-origin to the studio, cannot touch studio DOM/cookies; its only channel is postMessage, gated by origin pinning + payload validation (select/hover/ready only → form focus/highlight/status — capped blast radius). Trust model documented. |
| V5 | T | Frame redirects to another origin mid-session | Medium | Editor core pins ONE frameOrigin (from the resolved template); messages from any other origin drop; bridge shows "connecting" — hard, visible failure. |
| V6 | I | Story push delivers draft content to the member-configured frame origin (hostile target receives drafts) | Medium | Accepted (AR2): configuring a hostile target is self-compromise by a space.manage member; push payload is delivery-shaped, secret-free, `__i18n__`-stripped. Documented. |
| V7 | S | Editor inbound spoofing (other windows/origins) | High | `event.source === iframe.contentWindow` AND `event.origin === frameOrigin`; outbound always pinned, never `*` (B1/B2 carry over). |
| V8 | D | In-memory lock store lost on restart / stale lock UI | Low | v1 single-binary documented; clients poll (5 s) + heartbeat (10 s) re-converge; soft lock = no data loss. |
| V9 | I | Lock holder email disclosed in 409/GET to content.read/write holders | Low | By design (the banner); emails are member-visible already. |
| V10 | D/R | Takeover wars; lock events unaudited | Low | Soft lock by design; any ContentWrite holder may force. No audit in v1 — accepted, documented. |
| V11 | D | Autosave amplification: every save appends an immutable version → hundreds of versions per session | High | Accepted (AR3) with mitigations: 1500 ms debounce, autosave only while holding the lock, save skipped when content unchanged; **server-side version coalescing/pruning = run-8 backlog (already queued)**; documented guidance (publish regularly). |
| V12 | T | resolve-language recursive walk: prototype pollution / `__i18n__` leakage to the frame | Medium | Object.hasOwn key reads, no deep-merge, depth cap 32, **strip-all** `__i18n__` guarantee incl. unknown components; unit tests for all three. |
| V13 | T | Malformed preview_targets JSONB on read | Medium | Defensive json.Unmarshal in the repo (error → mapped error, never panic); writes always pass domain validation first. |
| V14 | I | e2e credentials leakage | Low | STUDIO_EMAIL/STUDIO_PASSWORD via env only; e2e not in CI; README warning. |
| V15 | T | Editor page XSS surface (lock emails, preview URLs, story JSON) | Low | React text rendering only; no dangerouslySetInnerHTML (S-series grep carries over); URL only in src/href attributes. |
| V16 | T | Editor side violating the frozen protocol (throwing on garbage, accepting v2) | Medium | createEditorCore mirrors parseMessage rules: version===1 gate, drop-don't-throw, Object.hasOwn type dispatch; node --test coverage. |
| V17 | T | Direction confusion: editor accepting editor→frame types inbound | Medium | Separate per-direction validator tables; inbound accepts ready/select/hover ONLY; tested. |

## Constraints per task

### Task 01 (V1, V13)
- space.Validate: template scheme http(s)+`{slug}`+≤500 chars; prefix `^[a-z0-9-/]*$` ≤100; ≤20 targets; name nonempty.
- Repo: defensive JSONB unmarshal (error mapped, no panic). Integration test incl. javascript: template → 422.

### Task 02 (V8, V9, V10)
- PUT/DELETE ContentWrite, GET ContentRead; KindToken → 403; user principals (+root) only.
- Single-binary in-memory store documented in code; lock DTO {locked_by{id,email}, expires_at, mine}; no audit (commented).
- Integration: acquire/conflict-409-with-email/renew/force/expiry/release/token-403.

### Task 03 (V5, V7, V16, V17)
- createEditorCore(frameOrigin) → null on invalid origin (reuse isValidOriginEntry); inbound = frame→editor types ONLY via own-property tables; version gate; drop-don't-throw; outbound builders emit editor→frame types only, target pinned to frameOrigin (callers must never use `*`).
- Tests: origin pinning, direction separation (story sent TO editor is dropped), version 2 drop, malformed payloads, readyReceived transition, invalid frameOrigin → null.

### Task 04 (V1, V2)
- Client-side template validation mirrors server (http(s), {slug}); resolved URL used only as attribute values; server authoritative.

### Task 05 (V12)
- Object.hasOwn reads; depth cap 32; strip-all `__i18n__` guarantee incl. unknown components; no mutation of input. Unit tests: nesting, depth overflow, unknown components, own-__proto__ content keys.

### Task 06 (V4, V5, V7, V15)
- iframe sandbox exactly `allow-scripts allow-same-origin allow-forms` with rationale comment; frameOrigin = origin of the resolved URL; source+origin double check in the hook; no `*` anywhere; lock emails/URLs rendered as text/attributes only.

### Task 07 (V11)
- Autosave only while `mine`; 1500 ms debounce; skip when payload deep-equal to last saved; release on unmount/pagehide (keepalive); read-only mode blocks edits AND autosave.

### Task 09 (V14)
- Credentials from env; e2e/README warns manual/QA-only, never CI.

### Task 10 (V3, V4, V6, V8, V10, V11)
- docs/visual-editor.md carries the trust model (sandbox + origin boundary), AR1-AR3 narratives, lock semantics, autosave/version-growth guidance.
- Verification: two-session lock probes (acquire/409/takeover), javascript: template 422, /visual renders with resolved src, e2e executed or documented fallback.

## Accepted risks
- **AR1 (V3)** Preview secret in member-readable template + URL history; gates draft viewing only. Documented; secret-less preview recommended for public-draft sites (future).
- **AR2 (V6)** Draft content pushed to member-configured origins; hostile target = self-compromise; payload secret-free and delivery-shaped.
- **AR3 (V11)** Autosave version growth; client mitigations now, retention/pruning in run-8 backlog (queued since run 1/4).
- **AR4 (V8/V10)** Ephemeral unaudited soft locks, single instance; v1 scope, WS hub + audit revisit run 8.

## Blockers
**None.** V1/V11/V12/V16/V17 all have concrete in-scope mitigations gated above.
