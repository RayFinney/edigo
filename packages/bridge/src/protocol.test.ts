import { test } from "node:test";
import assert from "node:assert/strict";

import {
  PROTOCOL,
  VERSION,
  createBridgeCore,
  createEditorCore,
  createMessage,
  editable,
  editableField,
  parseMessage,
  validateAllowedOrigins,
} from "./protocol.js";

const EDITOR = "https://studio.example.com";
const OTHER = "http://localhost:3000";
const ALLOW = [EDITOR, OTHER];

function msg(over: Record<string, unknown> = {}): Record<string, unknown> {
  return { protocol: PROTOCOL, version: VERSION, type: "ping", payload: {}, ...over };
}

test("validateAllowedOrigins accepts exact origins and dedupes", () => {
  assert.deepEqual(validateAllowedOrigins([EDITOR, OTHER, EDITOR]), [EDITOR, OTHER]);
});

test("validateAllowedOrigins refuses invalid lists [B3]", () => {
  const bad: unknown[] = [
    [],
    ["*"],
    ["null"],
    [EDITOR, "*"], // one bad entry poisons the list
    ["https://a.example.com/"], // trailing slash: not a serialized origin
    ["https://a.example.com/path"],
    ["a.example.com"], // no scheme
    ["ftp://a.example.com"],
    ["https://A.example.com"], // not the canonical serialization
    [42],
    "https://a.example.com", // not an array
    undefined,
  ];
  for (const entries of bad) {
    assert.equal(validateAllowedOrigins(entries), null, JSON.stringify(entries));
  }
});

test("parseMessage rejects non-allowlisted origins before parsing [B2]", () => {
  const res = parseMessage(msg(), "https://evil.example.com", ALLOW);
  assert.deepEqual(res, { ok: false, reason: "origin" });
});

test("parseMessage rejects malformed envelopes, never throws [B4]", () => {
  const cases: Array<[unknown, string]> = [
    [null, "envelope"],
    ["ping", "envelope"],
    [42, "envelope"],
    [[], "envelope"],
    [new Date(), "envelope"], // not a plain object
    [msg({ protocol: "other" }), "envelope"],
    [msg({ version: "1" }), "envelope"],
    [msg({ version: 1.5 }), "envelope"],
    [msg({ version: 2 }), "version"], // newer than supported: rejected
    [msg({ version: 0 }), "version"],
    [msg({ type: "save" }), "unknown-type"], // unknown type: ignored
    [msg({ type: "constructor" }), "unknown-type"], // prototype names are not types [B5]
    [msg({ type: "__proto__" }), "unknown-type"],
    [msg({ type: 7 }), "unknown-type"],
    [msg({ payload: null }), "payload"],
    [msg({ payload: "x" }), "payload"],
  ];
  for (const [raw, reason] of cases) {
    assert.deepEqual(parseMessage(raw, EDITOR, ALLOW), { ok: false, reason }, JSON.stringify(raw));
  }
});

test("parseMessage validates per-type payload schemas [B21]", () => {
  const good: Array<Record<string, unknown>> = [
    msg({ type: "ping", payload: {} }),
    msg({ type: "ready", payload: { url: "https://site.example.com/", protocolVersion: 1 } }),
    msg({ type: "select", payload: { uid: "0197a3a3-aaaa-bbbb-cccc-1234567890ab" } }),
    msg({ type: "hover", payload: { uid: null } }),
    msg({ type: "story", payload: { story: { uuid: "x" }, language: "de" } }),
    msg({ type: "highlight", payload: { uid: "abc-123" } }),
    msg({ type: "highlight", payload: { uid: null } }),
  ];
  for (const raw of good) {
    assert.equal(parseMessage(raw, EDITOR, ALLOW).ok, true, JSON.stringify(raw));
  }
  const bad: Array<Record<string, unknown>> = [
    msg({ type: "ready", payload: { url: 7, protocolVersion: 1 } }),
    msg({ type: "ready", payload: {} }),
    msg({ type: "select", payload: { uid: null } }),
    msg({ type: "select", payload: { uid: "has space" } }),
    msg({ type: "select", payload: { uid: 'a"]{}' } }), // selector/css metacharacters [B6]
    msg({ type: "select", payload: { uid: "a".repeat(65) } }),
    msg({ type: "select", payload: { uid: "" } }),
    msg({ type: "hover", payload: { uid: 1 } }),
    msg({ type: "story", payload: { story: [], language: "en" } }),
    msg({ type: "story", payload: { story: new Date(), language: "en" } }),
    msg({ type: "story", payload: { story: { a: 1 } } }), // language missing
    msg({ type: "story", payload: { language: "en" } }),
    msg({ type: "highlight", payload: { uid: "a'b" } }),
  ];
  for (const raw of bad) {
    assert.deepEqual(parseMessage(raw, EDITOR, ALLOW), { ok: false, reason: "payload" }, JSON.stringify(raw));
  }
});

test("createMessage produces a v1 envelope", () => {
  assert.deepEqual(createMessage("select", { uid: "abc" }), {
    protocol: "edigo-bridge",
    version: 1,
    type: "select",
    payload: { uid: "abc" },
  });
});

test("createBridgeCore refuses invalid allowlists [B3]", () => {
  assert.equal(createBridgeCore([]), null);
  assert.equal(createBridgeCore(["*"]), null);
  assert.equal(createBridgeCore([EDITOR, "not-an-origin"]), null);
});

test("core binds editorOrigin from the first valid message and stays sticky [B2]", () => {
  const core = createBridgeCore(ALLOW)!;
  assert.equal(core.editorOrigin, null);
  // pre-handshake: outbound goes to every allowlist entry, never "*" [B1]
  assert.deepEqual([...core.outboundTargets()], ALLOW);
  assert.ok(!core.outboundTargets().includes("*"));

  // invalid message does not bind
  assert.equal(core.handleInbound({ junk: true }, EDITOR), null);
  assert.equal(core.editorOrigin, null);

  // first valid message binds
  const accepted = core.handleInbound(msg(), EDITOR);
  assert.equal(accepted?.type, "ping");
  assert.equal(core.editorOrigin, EDITOR);
  assert.deepEqual([...core.outboundTargets()], [EDITOR]);

  // a different origin is dropped even though it is allowlisted (sticky)
  assert.equal(core.handleInbound(msg(), OTHER), null);
  assert.equal(core.editorOrigin, EDITOR);

  // the bound origin keeps working
  assert.equal(core.handleInbound(msg({ type: "highlight", payload: { uid: null } }), EDITOR)?.type, "highlight");
});

test("core drops non-allowlisted origins and never binds them", () => {
  const core = createBridgeCore(ALLOW)!;
  assert.equal(core.handleInbound(msg(), "https://evil.example.com"), null);
  assert.equal(core.editorOrigin, null);
});

test("createEditorCore refuses invalid frame origins [V5]", () => {
  for (const bad of ["*", "null", "https://a.example.com/path", "a.example.com", "", 42, undefined]) {
    assert.equal(createEditorCore(bad as never), null, JSON.stringify(bad));
  }
});

test("editor core pins inbound to the frame origin and tracks ready [V7,V16]", () => {
  const core = createEditorCore(EDITOR)!;
  assert.equal(core.frameOrigin, EDITOR);
  assert.equal(core.readyReceived, false);

  const ready = msg({ type: "ready", payload: { url: "https://site.example.com/", protocolVersion: 1 } });
  // wrong origin drops, even with a valid message
  assert.equal(core.handleInbound(ready, OTHER), null);
  assert.equal(core.readyReceived, false);
  // pinned origin accepts
  assert.equal(core.handleInbound(ready, EDITOR)?.type, "ready");
  assert.equal(core.readyReceived, true);
  // select/hover accepted with valid payloads
  assert.equal(core.handleInbound(msg({ type: "select", payload: { uid: "abc-1" } }), EDITOR)?.type, "select");
  assert.equal(core.handleInbound(msg({ type: "hover", payload: { uid: null } }), EDITOR)?.type, "hover");
  // malformed payload and newer version drop, never throw
  assert.equal(core.handleInbound(msg({ type: "select", payload: { uid: "bad uid" } }), EDITOR), null);
  assert.equal(core.handleInbound(msg({ version: 2 }), EDITOR), null);
  assert.equal(core.handleInbound("garbage", EDITOR), null);
});

test("editor core enforces direction separation [V17]", () => {
  const core = createEditorCore(EDITOR)!;
  // editor→frame types arriving INBOUND are dropped even when well-formed
  for (const raw of [
    msg({ type: "story", payload: { story: { a: 1 }, language: "en" } }),
    msg({ type: "highlight", payload: { uid: null } }),
    msg({ type: "ping", payload: {} }),
  ]) {
    assert.equal(core.handleInbound(raw, EDITOR), null, JSON.stringify(raw));
  }
});

test("editor core outbound builders emit valid editor→frame envelopes", () => {
  const core = createEditorCore(EDITOR)!;
  const story = core.makeStory({ uuid: "u", content: {} }, "de");
  assert.equal(story.type, "story");
  assert.equal(parseMessage(story, EDITOR, [EDITOR]).ok, true);
  assert.equal(core.makeHighlight("abc-1")?.type, "highlight");
  assert.equal(core.makeHighlight(null)?.type, "highlight");
  assert.equal(core.makeHighlight('a"]{}'), null); // invalid uid never leaves [B6]
  assert.equal(core.makePing().type, "ping");
});

test("editable emits the data attribute only for valid uids", () => {
  assert.deepEqual(editable({ _uid: "abc-123" }), { "data-edigo-uid": "abc-123" });
  assert.deepEqual(editable({ _uid: "bad uid" }), {});
  assert.deepEqual(editable({}), {});
  assert.deepEqual(editable(null), {});
  assert.deepEqual(editable(undefined), {});
});

test("select accepts an optional valid field and rejects invalid ones (v1.1) [P1,P2]", () => {
  const withField = msg({ type: "select", payload: { uid: "abc-1", field: "headline" } });
  const res = parseMessage(withField, EDITOR, [EDITOR]);
  assert.equal(res.ok, true);
  if (res.ok) assert.equal(res.message.payload.field, "headline"); // payload preserved

  // absent field stays valid (v1 behavior)
  assert.equal(parseMessage(msg({ type: "select", payload: { uid: "abc-1" } }), EDITOR, [EDITOR]).ok, true);

  // present-but-invalid rejects the whole message (strict)
  for (const bad of ["Headline", "_x", "has space", "a".repeat(65), 7, null, "constructor;"]) {
    const raw = msg({ type: "select", payload: { uid: "abc-1", field: bad } });
    assert.deepEqual(parseMessage(raw, EDITOR, [EDITOR]), { ok: false, reason: "payload" }, JSON.stringify(bad));
  }

  // the editor core passes the field through
  const core = createEditorCore(EDITOR)!;
  assert.equal(core.handleInbound(withField, EDITOR)?.payload.field, "headline");
});

test("editableField emits the data attribute only for valid names", () => {
  assert.deepEqual(editableField("headline"), { "data-edigo-field": "headline" });
  assert.deepEqual(editableField("cta_label"), { "data-edigo-field": "cta_label" });
  for (const bad of ["Headline", "_x", "1x", "has space", "a".repeat(65), ""]) {
    assert.deepEqual(editableField(bad), {}, bad);
  }
});
