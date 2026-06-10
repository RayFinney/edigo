# edigo bridge protocol — v1

The contract between the **frame** (a customer site rendering edigo content, running `@edigo/bridge`) and the **editor** (the edigo studio embedding that site in an iframe). Everything here is normative; the SDK and the editor implement this document, and changes require a version bump recorded in the changelog below.

## Transport & envelope

All communication is `window.postMessage` between the frame and its **parent** window. Every message is a JSON-serializable object:

```json
{ "protocol": "edigo-bridge", "version": 1, "type": "<type>", "payload": { } }
```

Receivers **MUST**:
- drop any message whose `protocol` is not `"edigo-bridge"`;
- drop messages with `version` greater than the highest version they support (no error reply);
- **ignore unknown `type` values** (forward compatibility);
- validate the per-type payload schema below and **drop — never throw on —** anything malformed.

## Origin rules (the security core)

1. The frame activates the bridge only with an **explicit, non-empty allowlist of editor origins**. Allowlist entries MUST be exact serialized origins (`scheme://host[:port]`, no path, no trailing slash). `*` and `"null"` are invalid entries and MUST cause the bridge to refuse activation. `http:` origins are acceptable only for local development.
2. Inbound: the frame MUST accept a message only when **both** hold: `event.source === window.parent` AND `event.origin` is exactly equal to an allowlist entry.
3. The first valid inbound message **binds** `editorOrigin = event.origin` for the session (sticky). Messages from any other origin — allowed or not — MUST then be dropped. Rebinding requires destroying and re-initializing the bridge.
4. Outbound **before** binding (the initial `ready`): the frame MUST post the message once **per allowlist entry**, each call with that entry as `targetOrigin`. `targetOrigin: "*"` is forbidden in every circumstance.
5. Outbound **after** binding: every message is posted with `targetOrigin = editorOrigin`.

## Token boundary

No message may ever contain tokens, secrets, session identifiers, or cookies. Draft content reaches the frame **server-side** (e.g. Next.js draft mode behind a preview secret); the editor pushes draft *story JSON* over the bridge — same browser, no credentials. The URL reported in `ready` MUST NOT contain credentials: preview entry points MUST redirect to a clean URL before any page that mounts the bridge.

## Messages — frame → editor

### `ready`
Sent on init (per-origin, rule 4) and as the reply to `ping`.
```json
{ "protocol": "edigo-bridge", "version": 1, "type": "ready",
  "payload": { "url": "https://preview.example.com/blog/post-1", "protocolVersion": 1 } }
```

### `select`
The user clicked an annotated element. `uid` is the component's `_uid` (charset `[A-Za-z0-9-]`, the server's UUID format). Since v1.1 the payload MAY carry `field` — the schema field name (charset `^[a-z][a-z0-9_]{0,63}$`) of the clicked element when the consumer annotated it with `editableField(name)` (`data-edigo-field`); the field element must lie inside the selected component's root. A present-but-invalid `field` drops the message; an absent `field` means blok-level selection (v1 behavior).
```json
{ "protocol": "edigo-bridge", "version": 1, "type": "select", "payload": { "uid": "0197a3a3-…", "field": "headline" } }
```

### `hover`
Pointer entered (`uid` string) or left (`uid: null`) an annotated element. Senders SHOULD throttle (~100 ms).
```json
{ "protocol": "edigo-bridge", "version": 1, "type": "hover", "payload": { "uid": "0197a3a3-…" } }
```

## Messages — editor → frame

### `story`
The full draft story for live rendering. `story` MUST be a plain object (the delivery-shaped story: `uuid, name, slug, full_slug, content_type, content`); `language` a string. The frame **replaces** its story state wholesale — receivers MUST NOT deep-merge pushed JSON into existing state.
```json
{ "protocol": "edigo-bridge", "version": 1, "type": "story",
  "payload": { "story": { "uuid": "…", "content": { } }, "language": "de" } }
```

### `highlight`
Outline the element annotated with `uid` (or clear with `null`). The frame MUST validate `uid` against `^[A-Za-z0-9-]{1,64}$` and locate elements with an escaped attribute selector; styling MUST come from a static class — uid values never become stylesheet text.
```json
{ "protocol": "edigo-bridge", "version": 1, "type": "highlight", "payload": { "uid": "0197a3a3-…" } }
```

### `ping`
Liveness/handshake probe; the frame replies `ready`. Empty payload.

## Handshake sequence

```
editor                          frame (customer site, draft mode)
  |  ── loads iframe ──────────▶ |
  |                              |  initBridge({allowedOrigins})
  | ◀── ready (per-origin) ───── |        (rule 4)
  |  ── ping ──────────────────▶ |  binds editorOrigin (rule 3)
  | ◀── ready ────────────────── |        (pinned, rule 5)
  |  ── story {draft json} ────▶ |  re-renders
  | ◀── select {uid} ─────────── |  (user clicks)
  |  ── highlight {uid} ───────▶ |  (editor hovers a form field)
```

## DOM annotation

Components render `data-edigo-uid="<_uid>"` on their root element (the `editable(blok)` helper). The frame maps clicks/hovers via `closest('[data-edigo-uid]')`; the editor maps `select.uid` back to the form for that component.

## Changelog

- **v1.1** (2026-06-10) — ADDITIVE: optional `select.field` (schema field name) for field-level click-to-edit; `editableField(name)` annotation helper. The envelope `version` stays `1` — v1 receivers tolerate the extra key per the unknown-key rule and treat such selects as blok-level.
- **v1** (2026-06-10) — initial protocol: ready/select/hover (frame→editor), story/highlight/ping (editor→frame); origin rules 1–5; token boundary.
