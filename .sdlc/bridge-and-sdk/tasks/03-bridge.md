# Task 03 - packages/bridge

src/protocol.ts (pure): types, createMessage, parseMessage(raw, origin, allowedOrigins) -> message|null with reasons, isSupportedVersion. src/index.ts: initBridge({allowedOrigins, onStory?}) -> Bridge|null (null when top window or empty allowlist -> console.warn), wiring per FR2 incl. highlight style injection and destroy(). Tests (node --test over dist): protocol module table tests - origin rejection, malformed envelopes, version gate, unknown-type ignore; handshake state (editorOrigin captured from first valid message). Commit: task 03: @edigo/bridge.

## Security constraints
- Validate allowlist entries at init (reject '*','null',non-origins -> warn + null) [B3]; handler checks event.source===window.parent AND origin membership; sticky binding tested [B2]; pre-handshake ready per-origin pinned, no '*' anywhere (asserted) [B1]; static highlight stylesheet, uid charset regex + CSS.escape, invalid uid no-op [B6]; parseMessage validates payload shapes, never throws [B4,B21]; destroy() removes listener+style+state, double-destroy no-op [B22].
