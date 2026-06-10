// Seeds a demo space into a running edigo instance. Idempotent: existing
// space/types/stories/assets are reused (duplicate slug = success), only
// tokens are minted fresh on every run (raw values are shown exactly once
// by the API, so reruns cannot recover old ones).
//
// Usage:  EDIGO_ROOT_TOKEN=... [EDIGO_BASE_URL=http://localhost:8080] node scripts/seed.mjs [--remote]

const args = process.argv.slice(2);
const baseUrl = (process.env.EDIGO_BASE_URL ?? "http://localhost:8080").replace(/\/+$/, "");
const rootToken = process.env.EDIGO_ROOT_TOKEN;

function fail(msg) {
  console.error(`seed: ${msg}`);
  process.exit(1);
}

if (!rootToken) fail("EDIGO_ROOT_TOKEN is required");
const host = new URL(baseUrl).hostname;
if (!["localhost", "127.0.0.1", "[::1]", "::1"].includes(host) && !args.includes("--remote")) {
  fail(`refusing to seed non-localhost target ${baseUrl} — pass --remote if you really mean it`); // [B12]
}

async function api(method, path, body) {
  const isForm = typeof FormData !== "undefined" && body instanceof FormData;
  const res = await fetch(baseUrl + path, {
    method,
    headers: {
      authorization: `Bearer ${rootToken}`,
      ...(body !== undefined && !isForm ? { "content-type": "application/json" } : {}),
    },
    body: body === undefined ? undefined : isForm ? body : JSON.stringify(body),
  });
  if (!res.ok) throw new Error(`${method} ${path} -> ${res.status}: ${await res.text()}`);
  return res.status === 204 ? null : res.json();
}

// --- minimal PNG encoder (gradient placeholder hero image) ---------------

const CRC_TABLE = (() => {
  const t = new Uint32Array(256);
  for (let n = 0; n < 256; n++) {
    let c = n;
    for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
    t[n] = c >>> 0;
  }
  return t;
})();

function crc32(buf) {
  let c = 0xffffffff;
  for (const b of buf) c = CRC_TABLE[(c ^ b) & 0xff] ^ (c >>> 8);
  return (c ^ 0xffffffff) >>> 0;
}

function chunk(type, data) {
  const len = Buffer.alloc(4);
  len.writeUInt32BE(data.length);
  const body = Buffer.concat([Buffer.from(type, "ascii"), data]);
  const crc = Buffer.alloc(4);
  crc.writeUInt32BE(crc32(body));
  return Buffer.concat([len, body, crc]);
}

async function makePNG(width, height) {
  const { deflateSync } = await import("node:zlib");
  const ihdr = Buffer.alloc(13);
  ihdr.writeUInt32BE(width, 0);
  ihdr.writeUInt32BE(height, 4);
  ihdr[8] = 8; // bit depth
  ihdr[9] = 2; // color type: RGB
  const stride = width * 3 + 1;
  const raw = Buffer.alloc(stride * height);
  for (let y = 0; y < height; y++) {
    const row = y * stride;
    for (let x = 0; x < width; x++) {
      const i = row + 1 + x * 3;
      raw[i] = Math.round(23 + 60 * (x / width));
      raw[i + 1] = Math.round(37 + 40 * (y / height));
      raw[i + 2] = Math.round(84 + 120 * (x / width));
    }
  }
  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    chunk("IHDR", ihdr),
    chunk("IDAT", deflateSync(raw)),
    chunk("IEND", Buffer.alloc(0)),
  ]);
}

// --- seed steps -----------------------------------------------------------

async function ensureSpace() {
  const list = await api("GET", "/mgmt/v1/spaces");
  const existing = (list.spaces ?? []).find((s) => s.slug === "demo-site");
  if (existing) {
    console.log(`space demo-site exists (${existing.id})`);
    return existing.id;
  }
  const created = await api("POST", "/mgmt/v1/spaces", {
    name: "Demo",
    slug: "demo-site",
    default_language: "en",
    languages: ["en", "de"],
  });
  console.log(`created space demo-site (${created.id})`);
  return created.id;
}

const TYPES = [
  {
    name: "Hero",
    slug: "hero",
    kind: "nestable",
    schema: [
      { name: "headline", type: "text", translatable: true },
      { name: "tagline", type: "text", translatable: true },
      { name: "image", type: "link" },
    ],
  },
  {
    name: "Text section",
    slug: "text-section",
    kind: "nestable",
    schema: [
      { name: "heading", type: "text", translatable: true },
      { name: "body", type: "textarea", translatable: true },
    ],
  },
  {
    name: "Page",
    slug: "page",
    kind: "root",
    schema: [
      { name: "title", type: "text", required: true, translatable: true },
      { name: "body", type: "bloks", blok_whitelist: ["hero", "text-section"] },
    ],
  },
];

async function ensureContentTypes(spaceID) {
  const list = await api("GET", `/mgmt/v1/spaces/${spaceID}/content-types`);
  const bySlug = new Map((list.content_types ?? []).map((ct) => [ct.slug, ct.id]));
  for (const type of TYPES) {
    if (bySlug.has(type.slug)) {
      console.log(`content type ${type.slug} exists`);
      continue;
    }
    const created = await api("POST", `/mgmt/v1/spaces/${spaceID}/content-types`, type);
    bySlug.set(type.slug, created.id);
    console.log(`created content type ${type.slug}`);
  }
  return bySlug;
}

async function ensureAsset(spaceID) {
  const list = await api("GET", `/mgmt/v1/spaces/${spaceID}/assets?search=demo-hero`);
  const existing = (list.assets ?? []).find((a) => a.filename === "demo-hero.png");
  if (existing) {
    console.log(`asset demo-hero.png exists`);
    return existing.url;
  }
  const form = new FormData();
  form.append("file", new Blob([await makePNG(1280, 640)], { type: "image/png" }), "demo-hero.png");
  const created = await api("POST", `/mgmt/v1/spaces/${spaceID}/assets`, form);
  console.log(`uploaded asset demo-hero.png (${created.id})`);
  return created.url;
}

async function ensureStory(spaceID, pageTypeID, imageURL) {
  const list = await api("GET", `/mgmt/v1/spaces/${spaceID}/stories?folder=root`);
  const existing = (list.stories ?? []).find((s) => s.slug === "home");
  if (existing) {
    console.log(`story home exists (${existing.id})`); // duplicate slug = success [B13]
    return existing.id;
  }
  const created = await api("POST", `/mgmt/v1/spaces/${spaceID}/stories`, {
    name: "Home",
    slug: "home",
    content_type_id: pageTypeID,
    content: {
      title: "Home",
      title__i18n__de: "Startseite",
      body: [
        {
          component: "hero",
          headline: "Content, your way",
          headline__i18n__de: "Content, wie du ihn willst",
          tagline: "edigo is an open, self-hostable headless CMS with a visual editor.",
          tagline__i18n__de: "edigo ist ein offenes, selbst gehostetes Headless-CMS mit visuellem Editor.",
          image: baseUrl + imageURL,
        },
        {
          component: "text-section",
          heading: "Why edigo?",
          heading__i18n__de: "Warum edigo?",
          body: "Model content as typed components, deliver it over a fast read API, and edit it live inside your own frontend.",
          body__i18n__de:
            "Modelliere Inhalte als typisierte Komponenten, liefere sie über eine schnelle Read-API aus und bearbeite sie live im eigenen Frontend.",
        },
        {
          component: "text-section",
          heading: "Built-in image pipeline",
          heading__i18n__de: "Integrierte Bild-Pipeline",
          body: "Asset URLs accept w/h/fit/q/format=auto query params — modern formats and the right sizes without a build step.",
          body__i18n__de:
            "Asset-URLs akzeptieren die Query-Parameter w/h/fit/q/format=auto — moderne Formate in der richtigen Größe, ganz ohne Build-Schritt.",
        },
      ],
    },
  });
  console.log(`created story home (${created.id})`);
  return created.id;
}

const spaceID = await ensureSpace();
const types = await ensureContentTypes(spaceID);
const imageURL = await ensureAsset(spaceID);
const storyID = await ensureStory(spaceID, types.get("page"), imageURL);
await api("PUT", `/mgmt/v1/spaces/${spaceID}/stories/${storyID}/publish`);
console.log("published story home");

const delivery = await api("POST", `/mgmt/v1/spaces/${spaceID}/tokens`, {
  name: "demo-delivery",
  grade: "delivery",
  published_only: true,
});
const preview = await api("POST", `/mgmt/v1/spaces/${spaceID}/tokens`, {
  name: "demo-preview",
  grade: "delivery",
  published_only: false,
});
const { randomBytes } = await import("node:crypto");
const previewSecret = randomBytes(24).toString("hex");

console.log("\nWARNING: the lines below contain secrets (shown once — old demo tokens stay valid until deleted):\n"); // [B13]
console.log(`EDIGO_BASE_URL=${baseUrl}`);
console.log(`EDIGO_DELIVERY_TOKEN=${delivery.token}`);
console.log(`EDIGO_PREVIEW_TOKEN=${preview.token}`);
console.log(`EDIGO_PREVIEW_SECRET=${previewSecret}`);
console.log(`NEXT_PUBLIC_EDIGO_EDITOR_ORIGINS=http://localhost:4000`);
console.log(`\npreview entry: /api/preview?secret=${previewSecret}&slug=/`);
