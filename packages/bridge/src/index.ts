// DOM binding for the bridge protocol. All protocol decisions (origin
// checks, sticky binding, payload validation) live in ./protocol.js; this
// layer only wires window/document events to the core.

import { createBridgeCore, createMessage, FIELD_RE, UID_RE, VERSION, type BridgeMessage } from "./protocol.js";

export {
  PROTOCOL,
  VERSION,
  UID_RE,
  FIELD_RE,
  createMessage,
  parseMessage,
  validateAllowedOrigins,
  isValidOriginEntry,
  isSupportedVersion,
  createBridgeCore,
  createEditorCore,
  editable,
  editableField,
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
const HOVER_CLASS = "edigo-hover";
// Static stylesheet text — uid/field values never become stylesheet
// content [B6, P4]. The edigo visual-editing motif: hovered editable
// blocks get a teal 2px outline, the selected block a blue one (design
// tokens --editor-outline / --editor-selected). edigo-highlight =
// editor-driven selection; edigo-hover = the local pointer affordance on
// component roots (never field elements).
const HIGHLIGHT_STYLE =
  `.${HIGHLIGHT_CLASS}{outline:2px solid #3B5BFF;outline-offset:-2px;}` +
  `.${HOVER_CLASS}{outline:2px solid #0FB5BA;outline-offset:-2px;cursor:pointer;}`;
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

function annotatedComponent(target: EventTarget | null): { el: Element; uid: string } | null {
  if (!(target instanceof Element)) return null;
  const el = target.closest("[data-edigo-uid]");
  const uid = el?.getAttribute("data-edigo-uid") ?? null;
  return el !== null && el !== undefined && uid !== null && UID_RE.test(uid) ? { el, uid } : null;
}

// v1.1: the clicked field, if the consumer annotated one (editableField)
// AND it belongs to the selected component (the field element must live
// inside the component root — outer-component fields never leak in).
function annotatedField(target: EventTarget | null, componentEl: Element): string | null {
  if (!(target instanceof Element)) return null;
  const el = target.closest("[data-edigo-field]");
  if (el === null || !componentEl.contains(el)) return null;
  const name = el.getAttribute("data-edigo-field");
  return name !== null && FIELD_RE.test(name) ? name : null;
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
    const component = annotatedComponent(event.target);
    setHoverEl(component?.el ?? null);
    pendingHover = component?.uid ?? null;
    hoverQueued = true;
    if (hoverTimer === null) hoverTimer = setTimeout(flushHover, HOVER_THROTTLE_MS);
  };

  // Pointer leaving the document entirely clears the hover so the editor
  // never keeps a stale highlight (run-5 QA backlog).
  const onMouseLeave = (): void => {
    setHoverEl(null);
    pendingHover = null;
    hoverQueued = true;
    if (hoverTimer === null) hoverTimer = setTimeout(flushHover, HOVER_THROTTLE_MS);
  };

  const onClick = (event: MouseEvent): void => {
    const component = annotatedComponent(event.target);
    if (component === null) return;
    const field = annotatedField(event.target, component.el);
    post(createMessage("select", field !== null ? { uid: component.uid, field } : { uid: component.uid }));
  };

  // Local hover affordance: dashed outline on the component root under the
  // pointer — components only, never field elements (P4). Pure frame-local
  // UI; no protocol traffic.
  let hoverEl: Element | null = null;
  const setHoverEl = (el: Element | null): void => {
    if (el === hoverEl) return;
    hoverEl?.classList.remove(HOVER_CLASS);
    hoverEl = el;
    hoverEl?.classList.add(HOVER_CLASS);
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
      setHoverEl(null);
      applyHighlight(null);
      style.remove();
    },
  };
}
