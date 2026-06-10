import { test } from "node:test";
import assert from "node:assert/strict";
import { createServer, type Server } from "node:http";
import { once } from "node:events";
import { createElement, type ReactElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

import { EdigoComponent, editable, fetchStory, fetchStories, type Blok, type BlokComponentProps, type ComponentMap } from "./index.js";

function Page({ blok, components }: BlokComponentProps): ReactElement {
  const body = Array.isArray(blok.body) ? (blok.body as Blok[]) : [];
  return createElement(
    "main",
    { ...editable(blok) },
    body.map((child, i) => createElement(EdigoComponent, { key: child._uid ?? i, blok: child, components })),
  );
}

function Hero({ blok }: BlokComponentProps): ReactElement {
  return createElement("h1", { ...editable(blok) }, String(blok.title ?? ""));
}

const components: ComponentMap = { page: Page, hero: Hero };

test("renders nested bloks with data-edigo-uid annotations", () => {
  const story: Blok = {
    component: "page",
    _uid: "page-uid-1",
    body: [{ component: "hero", _uid: "hero-uid-1", title: "Hello <world>" }],
  };
  const html = renderToStaticMarkup(createElement(EdigoComponent, { blok: story, components }));
  assert.ok(html.includes('<main data-edigo-uid="page-uid-1">'), html);
  assert.ok(html.includes('<h1 data-edigo-uid="hero-uid-1">'), html);
  assert.ok(html.includes("Hello &lt;world&gt;"), html); // React escapes text [B17]
});

test("unknown component renders an escaped dev placeholder, null in production", () => {
  const blok: Blok = { component: "does-not-exist <script>", _uid: "u-1" };
  const dev = renderToStaticMarkup(createElement(EdigoComponent, { blok, components }));
  assert.ok(dev.includes("unknown component"), dev);
  assert.ok(dev.includes("does-not-exist &lt;script&gt;"), dev); // name is a text child [B17]

  const prev = process.env.NODE_ENV;
  process.env.NODE_ENV = "production";
  try {
    assert.equal(renderToStaticMarkup(createElement(EdigoComponent, { blok, components })), "");
  } finally {
    process.env.NODE_ENV = prev;
  }
});

test("dispatch is own-property only: prototype names are unknown components [B5]", () => {
  for (const name of ["constructor", "__proto__", "toString", "hasOwnProperty"]) {
    const html = renderToStaticMarkup(createElement(EdigoComponent, { blok: { component: name, _uid: "u-1" }, components }));
    assert.ok(html.includes("unknown component"), `${name}: ${html}`);
  }
});

test("story JSON with an own __proto__ key renders without polluting prototypes [B5]", () => {
  const blok = JSON.parse('{"component":"hero","_uid":"u-2","title":"ok","__proto__":{"polluted":true}}') as Blok;
  const html = renderToStaticMarkup(createElement(EdigoComponent, { blok, components }));
  assert.ok(html.includes("ok"), html);
  assert.equal(({} as Record<string, unknown>).polluted, undefined);
});

test("non-blok inputs render nothing", () => {
  for (const blok of [{}, { component: 7 }, null] as unknown[]) {
    assert.equal(renderToStaticMarkup(createElement(EdigoComponent, { blok: blok as Blok, components })), "");
  }
});

interface Captured {
  url: string;
  authorization: string | undefined;
}

async function withStub(
  status: number,
  body: unknown,
  run: (baseUrl: string, captured: Captured[]) => Promise<void>,
): Promise<void> {
  const captured: Captured[] = [];
  const server: Server = createServer((req, res) => {
    captured.push({ url: req.url ?? "", authorization: req.headers.authorization });
    res.writeHead(status, { "content-type": "application/json", connection: "close" });
    res.end(JSON.stringify(body));
  });
  server.listen(0, "127.0.0.1");
  await once(server, "listening");
  const addr = server.address();
  if (addr === null || typeof addr === "string") throw new Error("no address");
  try {
    await run(`http://127.0.0.1:${addr.port}`, captured);
  } finally {
    server.close();
  }
}

test("fetchStory assembles URL, query, and bearer auth", async () => {
  const story = { uuid: "u", name: "Post", slug: "post-1", full_slug: "blog/post-1", content_type: "page", content: {} };
  await withStub(200, { story }, async (baseUrl, captured) => {
    const got = await fetchStory("blog/post-1", { baseUrl: baseUrl + "/", token: "tok-123", version: "draft", language: "de" });
    assert.deepEqual(got, story);
    assert.equal(captured.length, 1);
    assert.equal(captured[0].url, "/cdn/v1/stories/blog/post-1?version=draft&language=de");
    assert.equal(captured[0].authorization, "Bearer tok-123");
  });
});

test("fetchStory returns null on 404 and throws on other errors", async () => {
  await withStub(404, { error: "not found" }, async (baseUrl) => {
    assert.equal(await fetchStory("ghost", { baseUrl, token: "t" }), null);
  });
  await withStub(403, { error: "forbidden" }, async (baseUrl) => {
    await assert.rejects(fetchStory("home", { baseUrl, token: "t" }), /status 403/);
  });
});

test("fetchStories assembles list filters", async () => {
  const list = { stories: [], total: 0, page: 1, per_page: 25 };
  await withStub(200, list, async (baseUrl, captured) => {
    const got = await fetchStories({ baseUrl, token: "tok", startsWith: "blog/", contentType: "page", page: 2, perPage: 10 });
    assert.deepEqual(got, list);
    assert.equal(captured[0].url, "/cdn/v1/stories?starts_with=blog%2F&content_type=page&page=2&per_page=10");
  });
});
