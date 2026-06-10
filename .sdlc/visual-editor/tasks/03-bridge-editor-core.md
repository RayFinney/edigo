# Task 03 - packages/bridge: editor core

- protocol.ts += createEditorCore(frameOrigin: string): EditorCore | null (null on invalid origin entry — reuse isValidOriginEntry). EditorCore: {handleInbound(raw, origin): BridgeMessage|null (accepts only frameOrigin; validates ready/select/hover payloads; unknown types dropped), makeStory(story, language), makeHighlight(uid|null), makePing(), readyReceived: boolean (set on first ready)}.
- Frame-perspective vs editor-perspective type sets: editor accepts FrameToEditorType only, emits EditorToFrameType only (table-driven, Object.hasOwn).
- Tests (protocol.test.ts): origin pinning (other origins dropped incl. allowlisted-looking ones), payload validation per type, version gate, unknown-type ignore, readyReceived transitions, outbound envelope shapes, invalid frameOrigin -> null.
- Re-export from index.ts. Version stays 0.1.x; protocol doc UNCHANGED.

Commit: task 03: bridge editor core.

## Security constraints
- Inbound = ready/select/hover ONLY (per-direction Object.hasOwn tables) [V17]; version===1 gate, drop-dont-throw [V16]; null on invalid frameOrigin; outbound pinned, never '*' [V5,V7]. Tests: direction separation, version drop, origin pinning.
