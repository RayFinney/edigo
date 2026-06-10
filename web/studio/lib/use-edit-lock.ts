"use client";

// Soft single-editor lock client: acquire on mount, heartbeat every 10s
// while held, poll every 5s while locked out, release on unmount/pagehide.
// Server TTL is 30s — a crashed tab frees itself (V8).

import { useCallback, useEffect, useRef, useState } from "react";
import { api, ApiError, currentCsrfToken } from "./api";

const HEARTBEAT_MS = 10_000;
const POLL_MS = 5_000;

export type LockState = "acquiring" | "mine" | "locked" | "error";

export interface LockHolder {
  id: string;
  email: string;
}

interface LockDTO {
  locked_by: LockHolder;
  expires_at: string;
  mine: boolean;
}

export interface EditLock {
  state: LockState;
  lockedBy: LockHolder | null;
  takeover: () => void;
}

function holderFrom(body: unknown): LockHolder | null {
  if (typeof body !== "object" || body === null) return null;
  const lockedBy = (body as { locked_by?: unknown }).locked_by;
  if (typeof lockedBy !== "object" || lockedBy === null) return null;
  const { id, email } = lockedBy as { id?: unknown; email?: unknown };
  return typeof id === "string" && typeof email === "string" ? { id, email } : null;
}

export function useEditLock(spaceId: string, storyId: string): EditLock {
  const path = `/mgmt/v1/spaces/${spaceId}/stories/${storyId}/lock`;
  const [state, setState] = useState<LockState>("acquiring");
  const [lockedBy, setLockedBy] = useState<LockHolder | null>(null);
  const stateRef = useRef(state);
  stateRef.current = state;

  const acquire = useCallback(
    async (force: boolean) => {
      try {
        const lock = await api<LockDTO>("PUT", path, force ? { force: true } : undefined);
        setState("mine");
        setLockedBy(lock.locked_by);
      } catch (err) {
        if (err instanceof ApiError && err.status === 409) {
          setState("locked");
          setLockedBy(holderFrom(err.body));
        } else {
          setState("error");
        }
      }
    },
    [path],
  );

  useEffect(() => {
    void acquire(false);

    const tick = setInterval(() => {
      if (stateRef.current === "mine") {
        void acquire(false); // renew; a steal flips us to "locked"
      }
    }, HEARTBEAT_MS);
    const poll = setInterval(() => {
      if (stateRef.current === "locked") {
        void acquire(false); // free or expired -> ours again
      }
    }, POLL_MS);

    const release = () => {
      if (stateRef.current !== "mine") return;
      // keepalive so the release survives navigation/close (best-effort)
      void fetch(path, {
        method: "DELETE",
        headers: { "X-CSRF-Token": currentCsrfToken() },
        credentials: "same-origin",
        keepalive: true,
      });
    };
    window.addEventListener("pagehide", release);
    return () => {
      clearInterval(tick);
      clearInterval(poll);
      window.removeEventListener("pagehide", release);
      release();
    };
  }, [acquire, path]);

  return { state, lockedBy, takeover: () => void acquire(true) };
}
