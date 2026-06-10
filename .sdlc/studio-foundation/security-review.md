# Security review — studio-foundation (run 6)

STRIDE review of the plan (FR1-FR9, tasks 01-09) before implementation. Threat series **S1-S32**. No blockers.

Correction applied to the agent's S29 finding: the existing field-name pattern `[a-z][a-z0-9_]*` already rejects `__proto__`/`_`-prefixed names (must start `[a-z]`); the constraint is downgraded to "verify with a test + client-side guard for `constructor`/`prototype` (which DO match the pattern)".

## Threat model

| ID | STRIDE | Threat | Severity | Mitigation |
|----|--------|--------|----------|------------|
| S1 | S | Malformed/invalid bearer gains access | High | Existing withAuth: invalid bearer = uniform 401, no cookie fallback. Task 01 must not relax. |
| S2 | S | Session cookie theft/forgery | High | Existing: HttpOnly, SameSite=Lax, Secure (prod), SHA-256 at rest, TTL. Studio: CSRF memory-only, never localStorage. |
| S3 | S | EDIGO_BASE_URL hijack / leak to client | Critical | Server-only env consumed exclusively by next.config.ts rewrites; no NEXT_PUBLIC_; bundle grep in task 09. |
| S4 | S | Studio/demo cookie collision on localhost | Medium | Cookie has no Domain attr; browsers isolate cookies per-port poorly (cookies are host-scoped, NOT port-scoped!) — dev risk only, both apps' cookies coexist by name (edigo_session vs __prerender_bypass, distinct names). Document; production = distinct hosts. |
| S5 | S | Login CSRF (pre-auth POST has no CSRF token) | Medium | Accepted (A1): JSON content-type required by handler, credentials non-ambient, double-keyed throttle. Document. |
| S6 | E | Instance admin self-escalation via role/user edits | Medium | is_admin settable only via admin-guarded PUT /users (server-derived); roles are space-scoped. Existing tests cover. |
| S7 | S | Delivery token used on management routes | Low | Grade checks in authz; studio only calls /mgmt. Accepted (A4). |
| S8 | T | Host-header confusion through proxy | Low | Go routing is path-based; no virtual-host logic. No action. |
| S9 | T | Rewrites become an open proxy | Medium | Rewrites are two explicit literal patterns to a fixed env destination; no user input in destination. Review in task 02. |
| S10 | T | Forwarded headers override CMS trust | Low | remoteHost() uses RemoteAddr, ignores X-Forwarded-For. No action. |
| S11 | I | CSRF token leakage (logs, persistence, URL) | Medium | Memory-only store, header-only transmission, never in URLs; no body logging; re-fetch via /auth/me on reload. |
| S12 | T | CSRF in a JS-readable cookie | High | Not applicable by design — token never cookied. Keep it that way. |
| S13 | T | Hop-by-hop header smuggling via rewrites | Low | Framework handles; no action. |
| S14 | T | Prototype pollution via story content JSON | High | Form state updates use shallow immutable copies keyed by schema field names (never arbitrary keys from content); no deep merge of API JSON; component dispatch own-property only (carries B5). |
| S15 | T | Upload filename path traversal | Low | Server stores by UUID; filename is metadata. Studio never path-joins filenames. |
| S16 | T | Webhook URL scheme abuse (file:, javascript:) | Medium | Server validates scheme + SSRF guard (run 4 W1/W2). Studio adds client-side http(s) check for UX. |
| S17 | T | SVG asset preview executes script | Medium | Run-2: SVG served Content-Disposition: attachment + CSP sandbox. Previews use plain `<img>` only. |
| S18 | I | Task-01 tenancy leak via membership JOIN | Critical | INNER JOIN memberships on user_id; integration test: member sees only theirs, admin all, token 403, root all. |
| S19 | I | Space enumeration via timing/errors | Low | Indexed join, uniform 403. Accepted. |
| S20 | I | Server error internals leaked in UI | Low | Existing generic 500s; studio renders only `error` + `details` fields, never raw exceptions. |
| S21 | I | Secrets in URLs/logs | Low | All secrets in JSON bodies; login POST body; no query-param secrets anywhere in studio. |
| S22 | I | User directory exposure (GET /users) | Low | Admin-guarded server-side; studio fetches it only for admins, falls back to UUID input on 403. |
| S23 | D | 401/403/429 retry storms | Medium | Query/mutation retry predicate: never retry 4xx; 401 → auth reset + login redirect once. |
| S24 | D | Upload flooding | Medium | MaxAssetBytes server cap (413 surfaced); rate limiting is infra-level. Accepted, documented. |
| S25 | D | Deep blok recursion hangs the client | Medium | BlokListEditor depth guard: disable add at depth ≥16 (server caps 32); tree expansion lazy + paginated. |
| S26 | D | Login brute force via studio | Low | Server throttle (double-keyed, argon2 gate) exists; studio never auto-retries login; 429 messaging. |
| S27 | E | Non-manager reaches settings mutations | Medium | Server guards authoritative (space.manage routes); UI hides/degrades on 403 — cosmetic only. |
| S28 | E | RBAC path-prefix boundary bypass | Low | Segment-boundary prefixMatches already tested (run 3). Server authoritative. |
| S29 | T | Reserved schema field names (constructor, prototype) | Medium | Pattern `[a-z][a-z0-9_]*` already blocks `__proto__`/`_*`; `constructor`/`prototype` DO match — server must reject reserved names (verify/extend domain validation + test); client-side guard for UX. Form state must never use field names as prototype-chain accessors (Object.hasOwn / Map). |
| S30 | D | Pathological schemas (thousands of fields) | Low | Server cap on schema length (≤100 fields) if absent; client disables add at cap. |
| S31 | R | Version history repudiation | Low | Immutable versions + actor attribution exist (run 3); restore = new draft via normal path. UI read-only. |
| S32 | R | Webhook delivery audit gaps | Low | Deliveries metadata shown; payload excluded by API design. No studio action. |

## Constraints per task

### Task 01 - Go: user-scoped space listing (S18, S6, S1)
- GET /mgmt/v1/spaces principal branch: root → all; KindUser+IsAdmin → all; KindUser → ListForUser(p.ID); KindToken → uniform 403.
- ListForUser = INNER JOIN memberships (`WHERE m.user_id = $1`), parameterized, ORDER BY name.
- Integration test MUST cover: member sees only member spaces; second space invisible; admin sees all; management token 403; root unchanged.
- Update docs/api/management.md spaces row.

### Task 02 - Studio scaffold + auth (S2, S3, S5, S9, S11, S12, S23)
- EDIGO_BASE_URL server-only (rewrites destination); no NEXT_PUBLIC_ variant; bundle grep later (task 09).
- Rewrites: exactly two literal patterns (/mgmt/v1/:path*, /cdn/v1/:path*); no catch-all.
- lib/api.ts: X-CSRF-Token on POST/PUT/PATCH/DELETE from memory store; credentials same-origin; FormData passthrough; ApiError {status, error, details}; NEVER retry 4xx.
- CSRF token memory-only (context/module var); reload recovers it via GET /auth/me (session re-issues), never persisted.
- 401 → auth reset + redirect to /login (once, no loop). 429 on login → "too many attempts" message, no auto-retry.
- No inline scripts, no dangerouslySetInnerHTML (whole app, all tasks).
- next build green without CMS.

### Task 03 - Shell + switcher (S18, S23, S27)
- Space list = server-filtered (task 01); no client-side filtering of a root list.
- 403/404 on space fetch → friendly no-access screen, no retry loop.

### Task 04 - Content-type builder (S29, S30)
- Verify server rejects reserved field names (`constructor`, `prototype` match the existing pattern!) — extend domain validation + unit/integration test if missing.
- Client-side reserved-name + duplicate-name validation for UX; server stays authoritative.
- Schema length cap: server ≤100 fields (add if missing, 422), client disables add at cap.
- kind/slug immutable in UI and API payloads.

### Task 05 - Content tree (S25, S27)
- Lazy, paginated folder expansion; no recursive prefetch of the whole tree.
- Move-dialog folder picker lazy as well.

### Task 06 - Story form (S14, S25, S23, S29)
- Form state: shallow immutable updates keyed by SCHEMA field names only; never deep-merge API JSON; never use content keys as object accessors without Object.hasOwn.
- Richtext v0 = JSON textarea with JSON.parse in try/catch (parse errors are user-facing validation, never thrown).
- Blok depth guard: disable add at depth ≥16.
- Mutations: no retry on 4xx; 422 details rendered as text.
- All values rendered as React text; datetime mapped via Date APIs, not string concat into HTML.

### Task 07 - Asset library (S15, S17, S24)
- Previews: plain `<img>` with CMS URL + transform params only; no object/iframe/embed; SVG relies on server attachment+sandbox headers.
- Filenames rendered as text everywhere; no path construction from filenames.
- Upload errors (413/422) surfaced; no automatic retry.

### Task 08 - Settings (S16, S22, S27, S11)
- Secrets (token/webhook/remote-hook): one-time dialog + clipboard copy; cleared from React state on close; never in Query cache (mutation response handled imperatively, not cached).
- Webhook URL client check: parses as URL, http(s) only (server authoritative).
- GET /users only attempted for is_admin principals; 403 fallback = UUID input.
- All tabs degrade gracefully on 403 (read-only/no-access state).

### Task 09 - Docs + verification (S3, S5, S11, S24)
- Bundle grep: compiled studio client output contains no EDIGO_BASE_URL value and no secret env names.
- docs/studio.md documents: proxy rationale (SameSite=Lax), CSRF model, login throttle, show-once policy, ops note on upload quotas, production host separation (S4).
- Live smoke includes a negative: non-member user cannot see the demo space in GET /spaces and gets 403 navigating to it.

## Accepted risks
- **A1 (S5)** Login CSRF unprotected pre-auth: JSON-only handler + non-ambient credentials + double-keyed throttle. Documented.
- **A2 (S20)** Server error hygiene trusted from runs 1-4 (generic 500s, no internals).
- **A3 (S4)** Dev cookie cohabitation on localhost ports; distinct names today; production = separate hosts. Documented.
- **A4 (S7)** Token-grade misuse caught server-side; studio never handles bearer tokens.
- **A5 (S11)** CSRF reload recovery via /auth/me; brief in-memory exposure is inherent to SPAs.
- **A6 (S24)** No per-user upload rate limit in v1; size cap only. Ops concern, documented.

## Blockers
**None.** All Critical/High threats (S3, S18, S14, S12, S1, S2) have concrete in-scope mitigations gated by task constraints above.
