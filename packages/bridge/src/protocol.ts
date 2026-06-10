// Pure implementation of docs/bridge-protocol.md v1. No DOM access in this
// module — everything here is unit-testable under plain node.

export const PROTOCOL = "edigo-bridge";
export const VERSION = 1;

export type FrameToEditorType = "ready" | "select" | "hover";
export type EditorToFrameType = "story" | "highlight" | "ping";
export type MessageType = FrameToEditorType | EditorToFrameType;

export interface BridgeMessage<T extends MessageType = MessageType> {
  protocol: typeof PROTOCOL;
  version: number;
  type: T;
  payload: Record<string, unknown>;
}

// _uid charset per protocol §highlight; uids never reach a selector or
// stylesheet without passing this [B6].
export const UID_RE = /^[A-Za-z0-9-]{1,64}$/;

// Field names (schema grammar) for the optional select.field key (v1.1) —
// gated before any DOM/selector use on either side [P1].
export const FIELD_RE = /^[a-z][a-z0-9_]{0,63}$/;

function isPlainObject(v: unknown): v is Record<string, unknown> {
  if (typeof v !== "object" || v === null || Array.isArray(v)) return false;
  const proto = Object.getPrototypeOf(v);
  return proto === Object.prototype || proto === null;
}

// Origin rule 1: exact serialized origins only; "*" and "null" refuse [B3].
export function isValidOriginEntry(entry: unknown): entry is string {
  if (typeof entry !== "string" || entry === "*" || entry === "null") return false;
  let url: URL;
  try {
    url = new URL(entry);
  } catch {
    return false;
  }
  if (url.protocol !== "http:" && url.protocol !== "https:") return false;
  return url.origin === entry;
}

// Returns the deduplicated allowlist, or null when the bridge must refuse
// activation (empty list or any invalid entry) [B3].
export function validateAllowedOrigins(entries: unknown): string[] | null {
  if (!Array.isArray(entries) || entries.length === 0) return null;
  const out: string[] = [];
  for (const e of entries) {
    if (!isValidOriginEntry(e)) return null;
    if (!out.includes(e)) out.push(e);
  }
  return out;
}

export function isSupportedVersion(v: unknown): boolean {
  return v === VERSION;
}

export function createMessage<T extends MessageType>(type: T, payload: Record<string, unknown>): BridgeMessage<T> {
  return { protocol: PROTOCOL, version: VERSION, type, payload };
}

// Own-property dispatch table; looked up via Object.hasOwn so hostile type
// strings like "constructor" fall through to unknown-type [B5].
const payloadValidators: Record<MessageType, (p: Record<string, unknown>) => boolean> = {
  ready: (p) => typeof p.url === "string" && typeof p.protocolVersion === "number",
  // v1.1: optional field (absent = blok-level); present-but-invalid rejects
  // the whole message (strict, P1)
  select: (p) =>
    typeof p.uid === "string" &&
    UID_RE.test(p.uid) &&
    (!Object.hasOwn(p, "field") || (typeof p.field === "string" && FIELD_RE.test(p.field))),
  hover: (p) => p.uid === null || (typeof p.uid === "string" && UID_RE.test(p.uid)),
  story: (p) => isPlainObject(p.story) && typeof p.language === "string",
  highlight: (p) => p.uid === null || (typeof p.uid === "string" && UID_RE.test(p.uid)),
  ping: () => true,
};

export type ParseFailure = "origin" | "envelope" | "version" | "unknown-type" | "payload";

export type ParseResult = { ok: true; message: BridgeMessage } | { ok: false; reason: ParseFailure };

// Validates an inbound message against the envelope, version gate, and
// per-type payload schema. Never throws; callers drop on ok:false [B4,B21].
export function parseMessage(raw: unknown, origin: string, allowedOrigins: readonly string[]): ParseResult {
  if (!allowedOrigins.includes(origin)) return { ok: false, reason: "origin" };
  if (!isPlainObject(raw) || raw.protocol !== PROTOCOL) return { ok: false, reason: "envelope" };
  if (typeof raw.version !== "number" || !Number.isInteger(raw.version)) return { ok: false, reason: "envelope" };
  if (!isSupportedVersion(raw.version)) return { ok: false, reason: "version" };
  if (typeof raw.type !== "string" || !Object.hasOwn(payloadValidators, raw.type)) {
    return { ok: false, reason: "unknown-type" };
  }
  const type = raw.type as MessageType;
  if (!isPlainObject(raw.payload) || !payloadValidators[type](raw.payload)) {
    return { ok: false, reason: "payload" };
  }
  return { ok: true, message: { protocol: PROTOCOL, version: raw.version, type, payload: raw.payload } };
}

export interface BridgeCore {
  readonly editorOrigin: string | null;
  handleInbound(raw: unknown, origin: string): BridgeMessage | null;
  outboundTargets(): readonly string[];
}

// Protocol state machine: validates the allowlist at construction, applies
// sticky editor-origin binding (rule 3) [B2], and answers which targetOrigins
// outbound messages may use (rules 4 and 5) [B1].
export function createBridgeCore(allowedOrigins: unknown): BridgeCore | null {
  const allowlist = validateAllowedOrigins(allowedOrigins);
  if (allowlist === null) return null;
  let editorOrigin: string | null = null;
  return {
    get editorOrigin() {
      return editorOrigin;
    },
    handleInbound(raw, origin) {
      if (editorOrigin !== null && origin !== editorOrigin) return null;
      const res = parseMessage(raw, origin, allowlist);
      if (!res.ok) return null;
      if (editorOrigin === null) editorOrigin = origin;
      return res.message;
    },
    outboundTargets() {
      return editorOrigin === null ? allowlist : [editorOrigin];
    },
  };
}

// Per-direction type sets (V17): the editor accepts frame→editor types only
// and emits editor→frame types only.
const FRAME_TO_EDITOR = new Set<MessageType>(["ready", "select", "hover"]);

export interface EditorCore {
  readonly frameOrigin: string;
  readonly readyReceived: boolean;
  // Returns the validated frame→editor message, or null (drop). Callers must
  // additionally check event.source === iframe.contentWindow (V7).
  handleInbound(raw: unknown, origin: string): BridgeMessage | null;
  makeStory(story: Record<string, unknown>, language: string): BridgeMessage<"story">;
  makeHighlight(uid: string | null): BridgeMessage<"highlight"> | null;
  makePing(): BridgeMessage<"ping">;
}

// Editor side of the protocol, pinned to exactly ONE frame origin — the
// origin of the resolved preview URL. Messages from anywhere else drop, and
// every outbound message must be posted with frameOrigin as targetOrigin,
// never "*" (V5, V7, V16).
export function createEditorCore(frameOrigin: unknown): EditorCore | null {
  if (!isValidOriginEntry(frameOrigin)) return null;
  const origin = frameOrigin;
  let readyReceived = false;
  return {
    get frameOrigin() {
      return origin;
    },
    get readyReceived() {
      return readyReceived;
    },
    handleInbound(raw, from) {
      if (from !== origin) return null;
      const res = parseMessage(raw, from, [origin]);
      if (!res.ok || !FRAME_TO_EDITOR.has(res.message.type)) return null;
      if (res.message.type === "ready") readyReceived = true;
      return res.message;
    },
    makeStory(story, language) {
      return createMessage("story", { story, language });
    },
    makeHighlight(uid) {
      if (uid !== null && !UID_RE.test(uid)) return null;
      return createMessage("highlight", { uid });
    },
    makePing() {
      return createMessage("ping", {});
    },
  };
}

// DOM annotation helper: spread onto a component's root element. Returns {}
// for anything that isn't a valid uid, so bad data can't reach the DOM.
export function editable(blok: { _uid?: unknown } | null | undefined): { "data-edigo-uid": string } | Record<string, never> {
  const uid = blok?._uid;
  if (typeof uid !== "string" || !UID_RE.test(uid)) return {};
  return { "data-edigo-uid": uid };
}

// Field-level annotation (v1.1): spread onto the element rendering ONE
// field's value; clicks on it select the owning blok AND focus that field.
export function editableField(name: string): { "data-edigo-field": string } | Record<string, never> {
  if (typeof name !== "string" || !FIELD_RE.test(name)) return {};
  return { "data-edigo-field": name };
}
