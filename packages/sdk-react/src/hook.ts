"use client";

import { useEffect, useState } from "react";
import type { Bridge } from "@edigo/bridge";
import type { Story } from "./fetch.js";

export interface UseEdigoStoryOptions {
  allowedOrigins?: string[];
}

// Client hook for live preview: returns the server-fetched story until the
// editor pushes a draft over the bridge, then the pushed story. Pushed
// stories REPLACE state wholesale — never merged into existing state [B5].
// SSR-safe (bridge import and DOM access happen inside the effect); with no
// allowedOrigins, or outside an iframe, it degrades to the initial story.
export function useEdigoStory(initialStory: Story, options?: UseEdigoStoryOptions): Story {
  const [story, setStory] = useState(initialStory);
  const originsKey = options?.allowedOrigins?.join("|") ?? "";
  useEffect(() => {
    const allowedOrigins = originsKey === "" ? [] : originsKey.split("|");
    if (allowedOrigins.length === 0) return;
    let bridge: Bridge | null = null;
    let cancelled = false;
    void import("@edigo/bridge").then(({ initBridge }) => {
      if (cancelled) return;
      bridge = initBridge({
        allowedOrigins,
        onStory: (next) => setStory(next as unknown as Story),
      });
    });
    return () => {
      cancelled = true;
      bridge?.destroy();
    };
  }, [originsKey]);
  return story;
}
