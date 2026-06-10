import { test } from "node:test";
import assert from "node:assert/strict";
import { createHmac } from "node:crypto";
import { request } from "node:http";
import type { AddressInfo } from "node:net";
import { createPluginHost, Veto } from "./index.js";

const SECRET = "test-secret";

function sign(body: string, secret = SECRET): string {
  return "sha256=" + createHmac("sha256", secret).update(body).digest("hex");
}

// node:http with agent:false — one-off connections that close immediately,
// so the test runner's event loop never gets pinned by keep-alive sockets
// (fetch/undici silently strips the forbidden `connection` header).
function post(
  port: number,
  body: string,
  headers: Record<string, string>,
  method = "POST",
): Promise<{ status: number; json: any }> {
  return new Promise((resolve, reject) => {
    const req = request(
      {
        host: "127.0.0.1",
        port,
        method,
        path: "/",
        agent: false,
        headers: { "content-type": "application/json", connection: "close", ...headers },
      },
      (res) => {
        const chunks: Buffer[] = [];
        res.on("data", (c: Buffer) => chunks.push(c));
        res.on("end", () => {
          let json: any = null;
          try {
            json = JSON.parse(Buffer.concat(chunks).toString("utf8"));
          } catch {
            // non-json bodies are fine for status-only assertions
          }
          resolve({ status: res.statusCode ?? 0, json });
        });
      },
    );
    req.on("error", reject);
    if (method === "POST") req.write(body);
    req.end();
  });
}

async function startHost(setup: (host: ReturnType<typeof createPluginHost>) => void) {
  const host = createPluginHost({ secret: SECRET });
  setup(host);
  const server = host.listen(0);
  await new Promise<void>((resolve) => server.once("listening", resolve));
  const port = (server.address() as AddressInfo).port;
  return {
    server: {
      close() {
        server.closeAllConnections();
        server.close();
      },
    },
    port,
  };
}

test("constructor fails closed without a secret", () => {
  assert.throws(() => createPluginHost({ secret: "" }));
  // @ts-expect-error runtime guard
  assert.throws(() => createPluginHost({}));
});

test("rejects invalid signatures and non-POST", async () => {
  const { server, port } = await startHost(() => {});
  try {
    const body = JSON.stringify({ hook_point: "story.update", cmd: {} });
    let res = await post(port, body, { "x-edigo-signature": sign(body, "wrong") });
    assert.equal(res.status, 401);
    res = await post(port, body, { "x-edigo-signature": "sha256=zz" });
    assert.equal(res.status, 401);
    res = await post(port, body, {});
    assert.equal(res.status, 401);
    const get = await post(port, "", {}, "GET");
    assert.equal(get.status, 405);
  } finally {
    server.close();
  }
});

test("dispatches events on the verified body type", async () => {
  const seen: string[] = [];
  const { server, port } = await startHost((host) => {
    host.onEvent("story.published", (env, deliveryId) => {
      seen.push(`${env.type}:${env.id}:${deliveryId}`);
    });
  });
  try {
    // header claims a different type — dispatch must follow the body (W11)
    const body = JSON.stringify({ id: "e1", type: "story.published", space_id: "sp" });
    const res = await post(port, body, {
      "x-edigo-signature": sign(body),
      "x-edigo-event": "story.deleted",
      "x-edigo-delivery": "d9",
    });
    assert.equal(res.status, 200);
    assert.deepEqual(seen, ["story.published:e1:d9"]);
  } finally {
    server.close();
  }
});

test("event handler failure returns 500 so edigo retries", async () => {
  const { server, port } = await startHost((host) => {
    host.onEvent("story.published", () => {
      throw new Error("boom");
    });
  });
  try {
    const body = JSON.stringify({ id: "e1", type: "story.published" });
    const res = await post(port, body, { "x-edigo-signature": sign(body), "x-edigo-event": "x" });
    assert.equal(res.status, 500);
  } finally {
    server.close();
  }
});

test("before handler mutates the cmd", async () => {
  const { server, port } = await startHost((host) => {
    host.onBefore("story.update", (cmd) => ({ ...cmd, Name: "from-plugin" }));
  });
  try {
    const body = JSON.stringify({ hook_point: "story.update", space_id: "sp", cmd: { Name: "x" } });
    const res = await post(port, body, { "x-edigo-signature": sign(body) });
    assert.equal(res.status, 200);
    assert.equal(res.json.action, "continue");
    assert.equal(res.json.cmd.Name, "from-plugin");
  } finally {
    server.close();
  }
});

test("Veto produces a veto response", async () => {
  const { server, port } = await startHost((host) => {
    host.onBefore("story.publish", () => {
      throw new Veto("title contains TODO");
    });
  });
  try {
    const body = JSON.stringify({ hook_point: "story.publish", space_id: "sp", cmd: {} });
    const res = await post(port, body, { "x-edigo-signature": sign(body) });
    assert.equal(res.status, 200);
    assert.deepEqual(res.json, { action: "veto", message: "title contains TODO" });
  } finally {
    server.close();
  }
});

test("unhandled hook points continue unchanged", async () => {
  const { server, port } = await startHost(() => {});
  try {
    const body = JSON.stringify({ hook_point: "asset.delete", space_id: "sp", cmd: { ID: "a1" } });
    const res = await post(port, body, { "x-edigo-signature": sign(body) });
    assert.equal(res.status, 200);
    assert.deepEqual(res.json, { action: "continue", cmd: { ID: "a1" } });
  } finally {
    server.close();
  }
});

test("malformed json is a 400", async () => {
  const { server, port } = await startHost(() => {});
  try {
    const body = "{not json";
    const res = await post(port, body, { "x-edigo-signature": sign(body) });
    assert.equal(res.status, 400);
  } finally {
    server.close();
  }
});
