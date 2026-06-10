# @edigo/plugin-host

Write edigo plugins in TypeScript/JavaScript: receive **signed webhook events** and serve **remote hooks** (mutate or veto commands before they execute) through one tiny, zero-dependency HTTP host.

```ts
import { createPluginHost, Veto } from "@edigo/plugin-host";

const host = createPluginHost({ secret: process.env.EDIGO_PLUGIN_SECRET! });

host.onBefore("story.update", (cmd) => {
  if (String(cmd?.Content?.title ?? "").includes("TODO")) {
    throw new Veto("title still contains TODO");
  }
  return { ...cmd, Name: "normalized" }; // or return nothing to continue unchanged
});

host.onEvent("story.published", (envelope, deliveryId) => {
  console.log(envelope.type, envelope.entity_id, deliveryId);
});

host.listen(4242); // binds 127.0.0.1 by default
```

Register the same URL in edigo as a **webhook** (events) and/or a **remote hook** (before-hooks) — use the secret edigo returned at registration.

## Things to know

- **Signatures are mandatory and constant-time**; the constructor refuses an empty secret.
- **Deliveries are at-least-once** and redelivery is a feature: de-dupe on `envelope.id` / the delivery id, and consider rejecting stale `occurred_at`.
- Throwing `Veto` from `onBefore` rejects the operation (the user sees a 422 with your message, sanitized server-side). Any other thrown error is a 500 — edigo applies the hook's `failure_mode` (`closed` vetoes, `open` continues). **Use `failure_mode: "closed"` for anything security/compliance-relevant.**
- The publish/unpublish/delete commands are veto-only by design (no mutable fields); guard content at `story.update` time — see `examples/slug-guard`.
- **Deploy posture**: bind `127.0.0.1` when colocated with edigo; otherwise put TLS/reverse proxy in front. Never expose the bare host to the internet. Request bodies are capped at 1 MiB.

## Develop

```sh
npm install && npm test   # builds with tsc, runs node --test
```
