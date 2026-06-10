# Shared context — webhooks-plugin-runtime

Extends all prior run context files. Per-task commits.

## New surface
```
internal/
  domain/webhook/           # Subscription, Delivery, RemoteHook entities + validation
  app/webhook/              # subscription/delivery/remote-hook use cases + enqueue subscriber
  adapters/webhookworker/   # delivery poller (HTTP POST, signing, backoff) + SSRF-guarded client
  adapters/remotehooks/     # generic Before-hook dispatcher (wire protocol client)
  adapters/postgres/webhooks.go, remotehooks.go + migration 0011
  adapters/httpapi/webhooks.go, remotehooks.go
packages/plugin-host/       # TS package (src/, examples/, tests via node --test)
docs/webhooks-and-plugins.md
```

## Conventions added
- **Signing** (shared by webhooks + remote hooks): `X-Edigo-Signature: sha256=<hex>` = HMAC-SHA256(secret, raw request body). Helper in `domain/webhook/sign.go`; the plugin host implements the mirror with `timingSafeEqual`.
- **Backoff schedule**: `[30s, 2m, 10m, 1h, 6h]` constant in domain/webhook; attempt N failure sets `next_attempt_at = now + schedule[N-1]`; N > len → `dead`.
- **Worker pattern**: mirrors `bus.Forwarder` — poll loop (1s), `FOR UPDATE SKIP LOCKED` batch, per-delivery HTTP call OUTSIDE the row-claim tx? NO — keep simple: claim+process+update per batch inside one tx is wrong for slow HTTP; instead: claim batch by setting `status='inflight'` in a short tx, perform HTTP outside, write results in follow-up updates; on worker crash, `inflight` rows older than 60s are reclaimed by the poller (recovery clause). Document this in code.
- **SSRF guard**: custom `http.Transport` with `DialContext` that resolves and rejects loopback/link-local/private/ULA ranges per config flags; used by BOTH the webhook worker and the remote-hook dispatcher.
- **Remote-hook cmd JSON**: marshal cmd → `map[string]any`; pin `SpaceID`/`ID` keys after response merge; unmarshal onto fresh typed value via reflection on the original cmd's type.
- **Config additions**: `EDIGO_ALLOW_HTTP_WEBHOOKS` (default false), `EDIGO_ALLOW_PRIVATE_WEBHOOKS` (default false).
- **Hook/event names**: events `webhook.created/updated/deleted`, `remotehook.created/updated/deleted` (slim; never the secret/url? url is fine — no, urls can embed creds: payload carries ids only); hook points `webhook.create/update/delete`, `remotehook.create/update/delete`.
- Remote-hook point allowlist constant in domain/webhook: story.create|update|move|delete|publish|unpublish, contenttype.create|update|delete, asset.upload|update|delete, assetfolder.create|update|delete.

## Task order
01 domain+migration → 02 subscription/remote-hook use cases + repos + mgmt API → 03 enqueue subscriber + delivery worker + SSRF client → 04 remote-hook dispatcher → 05 integration tests (webhooks e2e, remote hooks e2e) → 06 plugin-host package + example + node tests → 07 docs + cross-language e2e. Commit after each.
