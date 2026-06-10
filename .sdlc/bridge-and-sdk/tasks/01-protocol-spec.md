# Task 01 - Bridge protocol spec

docs/bridge-protocol.md per FR1: envelope, message catalog (ready/select/hover/ping; story/highlight) with JSON examples, handshake sequence, normative origin rules (frame validates event.origin against an explicit allowlist; outbound pinned to the validated origin; never *), token boundary (no credentials over the bridge; draft content via server-side preview routes), forward-compat (ignore unknown types, reject newer versions), changelog section. Commit: task 01: bridge protocol spec v1.

## Security constraints
- Normative MUSTs: pre-handshake outbound posted once per allowlist entry with pinned targetOrigin; '*' forbidden always [B1]; event.source===window.parent + sticky editorOrigin binding [B2]; allowlist entry validity (exact origins, no '*'/'null'/paths) [B3]; per-type payload schemas, drop-don't-throw, ignore unknown types, reject newer versions [B4,B21]; no tokens/secrets/cookies in any message; ready.url free of credentials [B9,B10].
