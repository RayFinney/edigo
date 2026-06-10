// DOM binding for the bridge protocol. All protocol decisions (origin
// checks, sticky binding, payload validation) live in ./protocol.js; this
// layer only wires window/document events to the core.

import { createBridgeCore, createMessage, UID_RE, VERSION, type BridgeMessage } from "./protocol.js";

export {
  PROTOCOL,
  VERSION,
  UID_RE,
  createMessage,
  parseMessage,
  validateAllowedOrigins,
  isValidOriginEntry,
  isSupportedVersion,
  createBridgeCore,
  createEditorCore,
  editable,
} from "./protocol.js";
export type { BridgeMessage, BridgeCore, EditorCore, MessageType, ParseResult, ParseFailure } from "./protocol.js";

export interface BridgeOptions {
  allowedOrigins: string[];
  onStory?: (story: Record<string, unknown>, language: string) => void;
}

export interface Bridge {
  destroy(): void;
}

const HIGHLIGHT_CLASS = "edigo-highlight";
// Static stylesheet text — uid values never become stylesheet content [B6].
const HIGHLIGHT_STYLE = `.${HIGHLIGHT_CLASS}{outline:2px solid #2563eb;outline-offset:2px;}`;
const HOVER_THROTTLE_MS = 100;

function applyHighlight(uid: string | null): void {
  for (const el of Array.from(document.querySelectorAll("." + HIGHLIGHT_CLASS))) {
    el.classList.remove(HIGHLIGHT_CLASS);
  }
  if (uid === null || !UID_RE.test(uid)) return;
  const escaped = typeof CSS !== "undefined" && typeof CSS.escape === "function" ? CSS.escape(uid) : uid;
  for (const el of Array.from(document.querySelectorAll(`[data-edigo-uid="${escaped}"]`))) {
    el.classList.add(HIGHLIGHT_CLASS);
  }
}

function annotatedUid(target: EventTarget | null): string | null {
  if (!(target instanceof Element)) return null;
  const el = target.closest("[data-edigo-uid]");
  const uid = el?.getAttribute("data-edigo-uid") ?? null;
  return uid !== null && UID_RE.test(uid) ? uid : null;
}

// Activates the frame side of the bridge. Returns null (with a console.warn)
// when not embedded or when the allowlist is invalid — never throws.
export function initBridge(options: BridgeOptions): Bridge | null {
  if (typeof window === "undefined" || window.parent === window) return null;
  const core = createBridgeCore(options.allowedOrigins);
  if (core === null) {
    console.warn(
      "[edigo-bridge] not activating: allowedOrigins must be a non-empty list of exact origins (scheme://host[:port]); '*' and 'null' are rejected",
    );
    return null;
  }

  const post = (msg: BridgeMessage): void => {
    // Pre-binding: once per allowlist entry; after: pinned to editorOrigin.
    // targetOrigin "*" is forbidden in every circumstance [B1].
    for (const target of core.outboundTargets()) {
      if (target === "*") continue;
      window.parent.postMessage(msg, target);
    }
  };

  const ready = (): BridgeMessage =>
    createMessage("ready", { url: window.location.href, protocolVersion: VERSION });

  let lastHover: string | null = null;
  let pendingHover: string | null = null;
  let hoverQueued = false;
  let hoverTimer: ReturnType<typeof setTimeout> | null = null;

  const flushHover = (): void => {
    hoverTimer = null;
    if (!hoverQueued) return;
    hoverQueued = false;
    if (pendingHover !== lastHover) {
      lastHover = pendingHover;
      post(createMessage("hover", { uid: lastHover }));
    }
  };

  const onMouseOver = (event: MouseEvent): void => {
    pendingHover = annotatedUid(event.target);
    hoverQueued = true;
    if (hoverTimer === null) hoverTimer = setTimeout(flushHover, HOVER_THROTTLE_MS);
  };

  // Pointer leaving the document entirely clears the hover so the editor
  // never keeps a stale highlight (run-5 QA backlog).
  const onMouseLeave = (): void => {
    pendingHover = null;
    hoverQueued = true;
    if (hoverTimer === null) hoverTimer = setTimeout(flushHover, HOVER_THROTTLE_MS);
  };

  const onClick = (event: MouseEvent): void => {
    const uid = annotatedUid(event.target);
    if (uid !== null) post(createMessage("select", { uid }));
  };

  const onMessage = (event: MessageEvent): void => {
    if (event.source !== window.parent) return; // [B2]
    const msg = core.handleInbound(event.data, event.origin);
    if (msg === null) return;
    switch (msg.type) {
      case "ping":
        post(ready());
        break;
      case "story":
        options.onStory?.(msg.payload.story as Record<string, unknown>, msg.payload.language as string);
        break;
      case "highlight":
        applyHighlight(msg.payload.uid as string | null);
        break;
    }
  };

  const style = document.createElement("style");
  style.setAttribute("data-edigo-bridge", "");
  style.textContent = HIGHLIGHT_STYLE;
  document.head.appendChild(style);

  window.addEventListener("message", onMessage);
  document.addEventListener("click", onClick, true);
  document.addEventListener("mouseover", onMouseOver, true);
  document.documentElement.addEventListener("mouseleave", onMouseLeave);

  post(ready());

  let destroyed = false;
  return {
    destroy() {
      if (destroyed) return; // double-destroy is a no-op [B22]
      destroyed = true;
      window.removeEventListener("message", onMessage);
      document.removeEventListener("click", onClick, true);
      document.removeEventListener("mouseover", onMouseOver, true);
      document.documentElement.removeEventListener("mouseleave", onMouseLeave);
      if (hoverTimer !== null) clearTimeout(hoverTimer);
      applyHighlight(null);
      style.remove();
    },
  };
}
