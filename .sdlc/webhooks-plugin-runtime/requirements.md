# Requirements — webhooks-plugin-runtime (run 4)

Scope per ROADMAP run 4. Autonomous PO decisions with rationale.

## PO decisions

| Decision | Choice | Rationale |
|---|---|---|
| Webhook secrets | Server-generated (32 bytes), **stored plaintext** (HMAC signing requires it), returned exactly once at creation, never retrievable/loggable afterwards | Signing is the whole point; encrypting-at-rest with a key in the same env buys little in v1 |
| Webhook signature | `X-Edigo-Signature: sha256=<hex hmac-sha256(secret, raw body)>` + `X-Edigo-Event`, `X-Edigo-Delivery` headers; body = the event envelope JSON | GitHub-style; the plugin host verifies it |
| Delivery model | `webhook_deliveries` rows enqueued by a bus subscriber, drained by a poller worker (same pattern as the outbox forwarder): POST, 10s timeout; non-2xx/error → backoff `30s, 2m, 10m, 1h, 6h` → **dead** after 5 attempts; manual redelivery endpoint resets to pending | At-least-once continues end-to-end; DB-backed queue = restart-safe, inspectable |
| Webhook scope | Per space, per event-type list. Space-less events (`user.*`) are **not deliverable** via webhooks in v1 | Webhooks are a space integration surface; user events are instance-admin territory |
| SSRF posture | URL must be `https` (or `http` only when `EDIGO_ALLOW_HTTP_WEBHOOKS=true`); deliveries dial through a guard that rejects loopback/link-local/RFC1918/ULA targets **at connect time** (checked against the resolved IP) unless `EDIGO_ALLOW_PRIVATE_WEBHOOKS=true` (self-hosters integrating internal services opt in consciously) | Registration is space.manage-guarded but defense-in-depth is cheap; resolve-time check defeats DNS tricks |
| Remote hooks (sync) | `remote_hooks` per space: hook point (allowlisted: `story.*`, `asset.*`, `assetfolder.*`, `contenttype.*` — never user/role/membership/space/token points), url, server-generated secret, `timeout_ms` (default 2000, cap 5000), `failure_mode` `open`\|`closed`, `position` ordering, `disabled` | The roadmap's "plugins can hook every lifecycle" promise, bounded to non-privilege-bearing hook points |
| Remote-hook wire protocol | `POST {hook_point, space_id, cmd}` signed like webhooks; response `{action:"continue", cmd?}` (mutated cmd optional) or `{action:"veto", message}` (→ 422 to the API caller); timeout/network/5xx → per-registration failure mode: `open` = continue with the original cmd, `closed` = veto with a generic message | Mirrors the in-process Before-hook contract exactly |
| Cmd (de)serialization | Dispatcher marshals the Go cmd struct to JSON, sends it, and unmarshals the response onto a fresh value of the same type. **Auth-derived fields are pinned**: `SpaceID` (and `ID` for targeted cmds) are forcibly restored from the original after unmarshal — remote code cannot redirect a command cross-space/cross-entity | Turns the run-3 "convention" for in-process hooks into an enforced guarantee for remote ones |
| Dispatcher integration | One generic dispatcher registered (compile-time, in main) as a Before hook on every allowlisted hook point; it loads enabled remote hooks for (space, point) ordered by position and runs them sequentially, each receiving the previous mutation | Reuses the existing registry; zero changes to use cases |
| Plugin host | `packages/plugin-host`: TypeScript, **zero runtime dependencies** (node:http, node:crypto), dual API: `onBefore(point, handler)` (return mutated cmd or `throw new Veto(msg)`) and `onEvent(type, handler)`; verifies signatures, responds with the wire protocol; ships `examples/slug-guard` plugin (vetoes publish when the title contains "TODO"; logs published events) | TS-native plugin DX per the locked stack decision; no framework lock-in |
| Repo layout | Plain `packages/plugin-host/` with its own package.json/tsconfig; workspace tooling (pnpm/turbo) lands in run 5 as planned | Don't pull run-5 plumbing forward |
| Out of scope | Webhook payload templating/filtering beyond event types, per-delivery payload retention policies, remote AFTER-hooks (events cover observation), hook points for user/role/space lifecycles, plugin marketplace/distribution, mTLS | Later runs |

## Functional requirements

**FR1 Webhook subscriptions** — CRUD under `space.manage`: `{name, url, event_types[]}`; event types validated against the catalog (space-scoped types only); secret returned once; disable flag; update may rotate the secret on request (`rotate_secret: true` → new secret returned once).

**FR2 Delivery pipeline** — bus subscriber enqueues a delivery row per (matching subscription × event); worker polls due rows (`status='pending' AND next_attempt_at <= now`, FOR UPDATE SKIP LOCKED), POSTs signed payload, records attempts/last response status/truncated error (1 KiB); success → `delivered`; failure → backoff schedule then `dead`. Disabled subscriptions don't enqueue; deletion cascades deliveries.

**FR3 Delivery observability** — `GET .../webhooks/{id}/deliveries` (paginated, newest first: status, attempts, response_status, last_error, event type/id, timestamps); `POST .../deliveries/{id}/redeliver` resets attempts and goes pending immediately.

**FR4 Remote hooks** — CRUD under `space.manage` with hook-point allowlist; dispatcher per FR decisions; veto surfaces as 422 `{error:"validation", details:{hook:"<message>"}}` with the remote message sanitized (length-capped 200 chars, control chars stripped).

**FR5 Plugin host** — npm package per decisions; `createPluginHost({secret})`, `host.listen(port)`; one HTTP endpoint handling both webhook events (`X-Edigo-Event` present) and remote hooks (wire protocol body); signature verification mandatory (constant-time); unhandled hook points → `{action:"continue"}`; unhandled events → 200. Built + unit-tested with the node test runner (`node --test`), no deps.

**FR6 Docs** — `docs/webhooks-and-plugins.md` (subscription lifecycle, signature verification recipe with code, retry/dead-letter semantics, remote-hook protocol spec, plugin-host quickstart, example plugin walk-through, SSRF posture + env flags); api/management.md + configuration.md + extending.md updates (mark "run 4" items shipped).

## Non-functional
- No new Go deps. Worker shares the forwarder's lifecycle patterns (start in main, ctx shutdown).
- Remote-hook latency budget: the dispatcher adds zero queries when a space has no remote hooks for the point (per-point lookup, indexed; optional in-process 30s cache — decide in-task, note choice).
- Integration tests: webhook end-to-end against an in-test `httptest` receiver (signature verified in-test, retry → dead via DB time manipulation, redelivery); remote hook end-to-end (mutate, veto, timeout fail-open, fail-closed, SpaceID pin). Plugin host: `node --test` gated on node availability; one cross-language integration test (Go spawns the example plugin via node, registers it as webhook+remote hook, asserts veto + event receipt) — gated on node presence.
- All prior conventions carry over; per-task commits.
