# Webhooks & plugins

Two HTTP extension surfaces, both per-space and `space.manage`-guarded. **Note the trust implication: `space.manage` can now stream the space's events to any external URL and install command-mutating hooks — it is, transitively, full control of everything in the space.**

## Webhooks (async — observe events)

`POST /mgmt/v1/spaces/{id}/webhooks` `{name, url, event_types[]}` → the response contains the signing **secret exactly once** (rotate later with `rotate_secret: true` on update — also shown once). URLs must be `https` (`http` only with `EDIGO_ALLOW_HTTP_WEBHOOKS=true` — payloads then cross plaintext, dev only).

Every matching event POSTs the [envelope](extending.md) as JSON:

```
X-Edigo-Event:     story.published        (selects handling; verify against the body)
X-Edigo-Delivery:  <delivery id>          (stable across retries of one delivery)
X-Edigo-Signature: sha256=<hex hmac-sha256(secret, raw body)>
```

Deliverable events: every space-scoped type (see [extending](extending.md)); `user.*` is instance-level and never deliverable.

### Verifying (TS / Go)

```ts
import { createHmac, timingSafeEqual } from "node:crypto";
const expected = createHmac("sha256", secret).update(rawBody).digest();
const presented = Buffer.from(sigHeader.slice("sha256=".length), "hex");
const ok = presented.length === expected.length && timingSafeEqual(presented, expected);
```

```go
ok := webhook.VerifySignature(secret, rawBody, r.Header.Get("X-Edigo-Signature"))
```

### Delivery semantics (read carefully)

- **At-least-once.** Retries and manual redelivery make duplicates normal: **de-dupe on the envelope `id`** (or the delivery header) and consider rejecting stale `occurred_at` — the signature itself has no timestamp binding.
- Retry schedule on non-2xx/network failure: `30s, 2m, 10m, 1h, 6h`, then status **dead**.
- Inspect at `GET .../webhooks/{id}/deliveries` (status, attempts, response code, truncated error); revive any delivered/dead row with `POST .../deliveries/{id}/redeliver`.
- Delivery rows (including payload snapshots) are retained **indefinitely** in v1 — prune `webhook_deliveries` manually if volume matters.

## Remote hooks (sync — mutate or veto commands)

`POST /mgmt/v1/spaces/{id}/remote-hooks` `{hook_point, url, failure_mode, timeout_ms?, position?}` → secret once, same rules as webhooks. Up to **5 enabled hooks per point**; each times out at `timeout_ms` (100–5000, default 2000).

Dispatchable points: `story.create|update|move|delete|publish|unpublish`, `contenttype.create|update|delete`, `asset.update|delete`, `assetfolder.create|update|delete`. Privilege-bearing lifecycles (users, roles, spaces, tokens) and `asset.upload` are deliberately not dispatchable.

### Wire protocol

Request (signed like webhooks, header `X-Edigo-Hook: <point>`):
```json
{ "hook_point": "story.update", "space_id": "…", "cmd": { "SpaceID": "…", "ID": "…", "Name": "…", "Content": { … } } }
```
Respond `200` with one of:
```json
{ "action": "continue" }
{ "action": "continue", "cmd": { …mutated… } }
{ "action": "veto", "message": "shown to the user (sanitized, 200 chars)" }
```

**Mutation is default-deny**: only a per-point allowlist of fields is merged back (e.g. `story.update`: `Name`, `Content`); `SpaceID`/`ID` and unknown keys are always pinned to their original values. `publish`/`unpublish`/`delete` commands are **veto-only**. Every mutation still passes full domain validation afterwards.

### Failure modes — choose deliberately

- `closed`: hook unreachable/erroring/slow ⇒ the operation is rejected ("extension unavailable"). **Mandatory for security/compliance vetoes** — with `open`, an attacker who can DoS your plugin bypasses it.
- `open`: hook failure ⇒ the operation continues with the unmodified command (skips are WARN-logged). For enrichment only.
- Ordering: compile-time Go hooks run **before** remote hooks; a remote mutation is re-checked only by domain validation, not by earlier hooks.

## SSRF posture

Outbound calls (webhooks + remote hooks) go through a guarded client: DNS is resolved inside the dialer, every address is vetted, and the connection goes to the vetted IP literal — loopback, RFC1918, link-local, ULA, NAT64, CGNAT and friends are refused unless `EDIGO_ALLOW_PRIVATE_WEBHOOKS=true` (conscious self-hoster opt-in; WARN at startup). Redirects are refused outright. Proxies from the environment are ignored.

## @edigo/plugin-host (write plugins in TypeScript)

```ts
import { createPluginHost, Veto } from "@edigo/plugin-host";

const host = createPluginHost({ secret: [webhookSecret, remoteHookSecret] });
host.onBefore("story.update", (cmd) => {
  if (String(cmd?.Content?.title ?? "").includes("TODO")) throw new Veto("title still contains TODO");
});
host.onEvent("story.published", (env, deliveryId) => console.log(env.type, env.entity_id));
host.listen(4242); // 127.0.0.1 by default
```

Register the plugin's URL as both a webhook and a remote hook; pass each registration's secret to the host. **Deploy posture**: bind loopback when colocated; otherwise TLS/reverse proxy in front — never expose the bare host to the internet. Full walkthrough: `packages/plugin-host/README.md` and the `examples/slug-guard` plugin (vetoes TODO titles at `story.update` — publish commands carry no content by design, so draft-time guarding is the supported pattern).
