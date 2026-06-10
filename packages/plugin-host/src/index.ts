/**
 * @edigo/plugin-host — receive signed edigo webhooks and serve remote
 * hooks with a typed API. Zero runtime dependencies (node:http, node:crypto).
 *
 * Security posture: bind to 127.0.0.1 when colocated with edigo; put TLS /
 * a reverse proxy in front otherwise — never expose the bare host to the
 * internet (W23). Webhook delivery is at-least-once: de-dupe on the
 * envelope id / delivery id and consider rejecting stale occurred_at (W10).
 */
import { createServer, type IncomingMessage, type ServerResponse, type Server } from "node:http";
import { createHmac, timingSafeEqual } from "node:crypto";

/** The signed event envelope (the body of every webhook delivery). */
export interface Envelope {
  id: string;
  type: string;
  space_id: string;
  entity_id: string;
  actor: string;
  occurred_at: string;
  payload: unknown;
}

export interface HookContext {
  hookPoint: string;
  spaceId: string;
  /** X-Edigo-Hook delivery context; informational. */
  signatureVerified: true;
}

export type EventHandler = (envelope: Envelope, deliveryId: string) => void | Promise<void>;
export type BeforeHandler = (
  cmd: Record<string, unknown>,
  ctx: HookContext,
) => void | Record<string, unknown> | Promise<void | Record<string, unknown>>;

/** Throw inside an onBefore handler to veto the operation. */
export class Veto extends Error {}

const MAX_BODY = 1024 * 1024; // 1 MiB (W23)

export interface PluginHost {
  onEvent(type: string, handler: EventHandler): PluginHost;
  onBefore(hookPoint: string, handler: BeforeHandler): PluginHost;
  /** The raw request handler (useful for embedding/tests). */
  handler(req: IncomingMessage, res: ServerResponse): void;
  /** Start an HTTP server. Defaults to loopback-only binding. */
  listen(port: number, host?: string): Server;
}

export function createPluginHost(options: { secret: string | string[] }): PluginHost {
  // A plugin serving both surfaces (webhook + remote hook) holds one
  // server-generated secret per registration — accept several.
  const secrets = (Array.isArray(options?.secret) ? options.secret : [options?.secret]).filter(
    (s): s is string => typeof s === "string" && s.length > 0,
  );
  if (secrets.length === 0) {
    // W22: fail closed — a host without a secret would accept anything.
    throw new Error("createPluginHost requires at least one non-empty secret");
  }
  const eventHandlers = new Map<string, EventHandler[]>();
  const beforeHandlers = new Map<string, BeforeHandler[]>();

  function verify(raw: Buffer, header: string | undefined): boolean {
    if (!header || !header.startsWith("sha256=")) return false;
    let presented: Buffer;
    try {
      presented = Buffer.from(header.slice(7), "hex");
    } catch {
      return false;
    }
    for (const secret of secrets) {
      const expected = createHmac("sha256", secret).update(raw).digest();
      // W22: length pre-check — timingSafeEqual throws on unequal lengths.
      if (presented.length === expected.length && timingSafeEqual(presented, expected)) {
        return true;
      }
    }
    return false;
  }

  function respond(res: ServerResponse, status: number, body: unknown): void {
    const data = JSON.stringify(body);
    res.writeHead(status, { "content-type": "application/json" });
    res.end(data);
  }

  function handler(req: IncomingMessage, res: ServerResponse): void {
    if (req.method !== "POST") {
      respond(res, 405, { error: "method not allowed" });
      return;
    }
    const chunks: Buffer[] = [];
    let size = 0;
    let aborted = false;
    req.on("data", (chunk: Buffer) => {
      size += chunk.length;
      if (size > MAX_BODY) {
        aborted = true;
        respond(res, 413, { error: "body too large" });
        req.destroy();
        return;
      }
      chunks.push(chunk);
    });
    req.on("end", () => {
      if (aborted) return;
      void dispatch(Buffer.concat(chunks), req, res);
    });
  }

  async function dispatch(raw: Buffer, req: IncomingMessage, res: ServerResponse): Promise<void> {
    const signature = req.headers["x-edigo-signature"];
    if (!verify(raw, typeof signature === "string" ? signature : undefined)) {
      respond(res, 401, { error: "invalid signature" });
      return;
    }
    // W11: the header only selects the code path; dispatch keys on the
    // verified body's contents.
    if (typeof req.headers["x-edigo-event"] === "string") {
      await handleEvent(raw, req, res);
      return;
    }
    await handleHook(raw, res);
  }

  async function handleEvent(raw: Buffer, req: IncomingMessage, res: ServerResponse): Promise<void> {
    let envelope: Envelope;
    try {
      envelope = JSON.parse(raw.toString("utf8")) as Envelope;
    } catch {
      respond(res, 400, { error: "invalid json" });
      return;
    }
    const deliveryId = typeof req.headers["x-edigo-delivery"] === "string" ? req.headers["x-edigo-delivery"] : "";
    const handlers = eventHandlers.get(envelope.type) ?? [];
    try {
      for (const h of handlers) {
        await h(envelope, deliveryId);
      }
    } catch {
      // handler failure → 500 so edigo retries the delivery
      respond(res, 500, { error: "handler failed" });
      return;
    }
    respond(res, 200, { ok: true });
  }

  async function handleHook(raw: Buffer, res: ServerResponse): Promise<void> {
    let body: { hook_point?: string; space_id?: string; cmd?: Record<string, unknown> };
    try {
      body = JSON.parse(raw.toString("utf8"));
    } catch {
      respond(res, 400, { error: "invalid json" });
      return;
    }
    if (typeof body.hook_point !== "string" || typeof body.cmd !== "object" || body.cmd === null) {
      respond(res, 400, { error: "invalid hook request" });
      return;
    }
    const ctx: HookContext = {
      hookPoint: body.hook_point,
      spaceId: typeof body.space_id === "string" ? body.space_id : "",
      signatureVerified: true,
    };
    let current = body.cmd;
    // Unhandled hook points continue unchanged — fail-safe default.
    for (const h of beforeHandlers.get(body.hook_point) ?? []) {
      try {
        const out = await h(current, ctx);
        if (out && typeof out === "object") current = out;
      } catch (err) {
        if (err instanceof Veto) {
          respond(res, 200, { action: "veto", message: err.message });
          return;
        }
        respond(res, 500, { error: "handler failed" });
        return;
      }
    }
    respond(res, 200, { action: "continue", cmd: current });
  }

  const host: PluginHost = {
    onEvent(type, h) {
      const list = eventHandlers.get(type) ?? [];
      list.push(h);
      eventHandlers.set(type, list);
      return host;
    },
    onBefore(point, h) {
      const list = beforeHandlers.get(point) ?? [];
      list.push(h);
      beforeHandlers.set(point, list);
      return host;
    },
    handler,
    listen(port, bindHost = "127.0.0.1") {
      const server = createServer(handler);
      server.listen(port, bindHost);
      return server;
    },
  };
  return host;
}
