// Same-origin fetch wrapper for the proxied CMS APIs. The CSRF token lives
// in this module's memory only — never persisted anywhere [S11, S12]; reload
// recovery happens via GET /auth/me (the session re-issues it).

let csrfToken = "";

export function setCsrfToken(token: string): void {
  csrfToken = token;
}

let onUnauthorized: (() => void) | null = null;

export function setUnauthorizedHandler(handler: (() => void) | null): void {
  onUnauthorized = handler;
}

export class ApiError extends Error {
  constructor(
    public readonly status: number,
    public readonly error: string,
    public readonly details?: Record<string, string>,
    // full parsed response body — some endpoints (edit locks) return a
    // domain shape on error statuses (409 carries the lock holder)
    public readonly body?: unknown,
  ) {
    super(error);
    this.name = "ApiError";
  }
}

type Method = "GET" | "POST" | "PUT" | "PATCH" | "DELETE";
const MUTATING = new Set<Method>(["POST", "PUT", "PATCH", "DELETE"]);

export async function api<T = unknown>(method: Method, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = { Accept: "application/json" };
  if (MUTATING.has(method)) headers["X-CSRF-Token"] = csrfToken;
  let payload: BodyInit | undefined;
  if (body instanceof FormData) {
    payload = body; // browser sets the multipart boundary
  } else if (body !== undefined) {
    headers["Content-Type"] = "application/json";
    payload = JSON.stringify(body);
  }
  const res = await fetch(path, { method, headers, body: payload, credentials: "same-origin" });
  let parsed: { error?: unknown; details?: Record<string, string> } | undefined;
  const text = await res.text();
  if (text !== "") {
    try {
      parsed = JSON.parse(text);
    } catch {
      parsed = undefined;
    }
  }
  if (!res.ok) {
    if (res.status === 401) onUnauthorized?.();
    const message = typeof parsed?.error === "string" ? parsed.error : `request failed (${res.status})`;
    throw new ApiError(res.status, message, parsed?.details, parsed);
  }
  return parsed as T;
}

// For the rare non-api() call (keepalive lock release on pagehide).
export function currentCsrfToken(): string {
  return csrfToken;
}
