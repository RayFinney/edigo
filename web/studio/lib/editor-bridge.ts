"use client";

// React wiring for the editor side of the bridge protocol. All protocol
// decisions live in @edigo/bridge's createEditorCore; this hook only binds
// it to the iframe: inbound requires event.source === iframe.contentWindow
// AND the core's pinned origin check; outbound always targets frameOrigin —
// never "*" (V5, V7).

import { useCallback, useEffect, useRef, useState } from "react";
import { createEditorCore, FIELD_RE, type BridgeMessage, type EditorCore } from "@edigo/bridge";

export type EditorBridgeStatus = "idle" | "connecting" | "connected";

export interface EditorBridge {
  status: EditorBridgeStatus;
  pushStory: (story: Record<string, unknown>, language: string) => void;
  highlight: (uid: string | null) => void;
}

export function useEditorBridge({
  iframeRef,
  frameOrigin,
  onSelect,
  onHover,
}: {
  iframeRef: React.RefObject<HTMLIFrameElement | null>;
  frameOrigin: string | null;
  onSelect?: (uid: string, field?: string) => void;
  onHover?: (uid: string | null) => void;
}): EditorBridge {
  const [status, setStatus] = useState<EditorBridgeStatus>("idle");
  const coreRef = useRef<EditorCore | null>(null);
  const onSelectRef = useRef(onSelect);
  const onHoverRef = useRef(onHover);
  onSelectRef.current = onSelect;
  onHoverRef.current = onHover;

  const post = useCallback(
    (msg: BridgeMessage | null) => {
      const core = coreRef.current;
      if (core === null || msg === null) return;
      iframeRef.current?.contentWindow?.postMessage(msg, core.frameOrigin);
    },
    [iframeRef],
  );

  useEffect(() => {
    if (frameOrigin === null) {
      coreRef.current = null;
      setStatus("idle");
      return;
    }
    const core = createEditorCore(frameOrigin);
    coreRef.current = core;
    if (core === null) {
      setStatus("idle");
      return;
    }
    setStatus("connecting");

    const onMessage = (event: MessageEvent) => {
      if (event.source !== iframeRef.current?.contentWindow) return; // [V7]
      const msg = core.handleInbound(event.data, event.origin);
      if (msg === null) return;
      switch (msg.type) {
        case "ready":
          setStatus("connected");
          break;
        case "select": {
          // v1.1: optional field, re-validated here before it can ever reach
          // a DOM query (P1; the protocol layer already gates it too)
          const field = msg.payload.field;
          onSelectRef.current?.(
            msg.payload.uid as string,
            typeof field === "string" && FIELD_RE.test(field) ? field : undefined,
          );
          break;
        }
        case "hover":
          onHoverRef.current?.(msg.payload.uid as string | null);
          break;
      }
    };
    window.addEventListener("message", onMessage);

    // The frame announces itself with ready on load; ping covers the race
    // where the editor mounts after that (frame replies ready to ping).
    let tries = 0;
    const pinger = setInterval(() => {
      tries += 1;
      if (core.readyReceived || tries > 15) {
        clearInterval(pinger);
        return;
      }
      iframeRef.current?.contentWindow?.postMessage(core.makePing(), core.frameOrigin);
    }, 1000);

    return () => {
      window.removeEventListener("message", onMessage);
      clearInterval(pinger);
      coreRef.current = null;
    };
  }, [frameOrigin, iframeRef]);

  const pushStory = useCallback(
    (story: Record<string, unknown>, language: string) => {
      post(coreRef.current?.makeStory(story, language) ?? null);
    },
    [post],
  );

  const highlight = useCallback(
    (uid: string | null) => {
      post(coreRef.current?.makeHighlight(uid) ?? null);
    },
    [post],
  );

  return { status, pushStory, highlight };
}
