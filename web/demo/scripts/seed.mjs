// Seeds the demo space into a running edigo instance. Idempotent: existing
// space/types/stories/assets are reused; content-type schemas and the seeded
// story contents are upgraded in place (PUT) so re-seeding an older space
// yields the current demo site. Only tokens are minted fresh on every run
// (raw values are shown exactly once by the API, so reruns cannot recover
// old ones).
//
// Usage:  EDIGO_ROOT_TOKEN=... [EDIGO_BASE_URL=http://localhost:8080] \
//           node scripts/seed.mjs [--remote] [--preview-origin http://localhost:3000]
//
// --preview-origin sets a space preview target pointing at the demo app's
// /api/preview route (template gets the freshly minted preview secret).

const args = process.argv.slice(2);
const baseUrl = (process.env.EDIGO_BASE_URL ?? "http://localhost:8080").replace(/\/+$/, "");
const rootToken = process.env.EDIGO_ROOT_TOKEN;

function fail(msg) {
  console.error(`seed: ${msg}`);
  process.exit(1);
}

function argValue(name) {
  const i = args.indexOf(name);
  if (i !== -1) {
    if (args[i + 1] === undefined) fail(`${name} requires a value`);
    return args[i + 1];
  }
  const inline = args.find((a) => a.startsWith(`${name}=`));
  return inline?.slice(name.length + 1);
}

const previewOrigin = argValue("--preview-origin");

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

// --- minimal PNG encoder (generated gradient placeholder images) ----------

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

// Two-tone diagonal gradient: color `from` in the top-left corner blending
// into `to` in the bottom-right.
async function makePNG(width, height, from, to) {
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
      const t = (x / width + y / height) / 2;
      const i = row + 1 + x * 3;
      raw[i] = Math.round(from[0] + (to[0] - from[0]) * t);
      raw[i + 1] = Math.round(from[1] + (to[1] - from[1]) * t);
      raw[i + 2] = Math.round(from[2] + (to[2] - from[2]) * t);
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

const NESTABLES = ["hero", "feature-grid", "feature", "quote", "cta", "text-section", "image"];

// Order matters: bloks whitelists may only reference content types that
// already exist, so plain nestables come before the types that nest them.
const TYPES = [
  {
    name: "Hero",
    slug: "hero",
    kind: "nestable",
    schema: [
      { name: "headline", type: "text", required: true, translatable: true },
      { name: "tagline", type: "text", translatable: true },
      { name: "image", type: "link" },
      { name: "cta_label", type: "text", translatable: true },
      { name: "cta_link", type: "link" },
      { name: "secondary_cta_label", type: "text", translatable: true },
      { name: "secondary_cta_link", type: "link" },
    ],
  },
  {
    name: "Feature",
    slug: "feature",
    kind: "nestable",
    schema: [
      { name: "icon", type: "text" },
      { name: "title", type: "text", translatable: true },
      { name: "body", type: "textarea", translatable: true },
    ],
  },
  {
    name: "Feature grid",
    slug: "feature-grid",
    kind: "nestable",
    schema: [
      { name: "heading", type: "text", translatable: true },
      { name: "features", type: "bloks", blok_whitelist: ["feature"] },
    ],
  },
  {
    name: "Quote",
    slug: "quote",
    kind: "nestable",
    schema: [
      { name: "text", type: "textarea", translatable: true },
      { name: "attribution", type: "text" },
    ],
  },
  {
    name: "Call to action",
    slug: "cta",
    kind: "nestable",
    schema: [
      { name: "heading", type: "text", translatable: true },
      { name: "body", type: "textarea", translatable: true },
      { name: "button_label", type: "text", translatable: true },
      { name: "button_link", type: "link" },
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
    name: "Image",
    slug: "image",
    kind: "nestable",
    schema: [
      { name: "image", type: "link" },
      { name: "caption", type: "text", translatable: true },
      { name: "alt", type: "text", translatable: true },
    ],
  },
  {
    name: "Page",
    slug: "page",
    kind: "root",
    schema: [
      { name: "title", type: "text", required: true, translatable: true },
      { name: "body", type: "bloks", blok_whitelist: NESTABLES },
    ],
  },
  {
    name: "Blog post",
    slug: "blog-post",
    kind: "root",
    schema: [
      { name: "title", type: "text", required: true, translatable: true },
      { name: "excerpt", type: "textarea", translatable: true },
      { name: "cover", type: "link" },
      { name: "body", type: "bloks", blok_whitelist: ["text-section", "image", "quote"] },
    ],
  },
];

function normalizeSchema(schema) {
  return JSON.stringify(
    (schema ?? []).map((f) => ({
      name: f.name,
      type: f.type,
      required: f.required === true,
      translatable: f.translatable === true,
      options: f.options ?? [],
      blok_whitelist: f.blok_whitelist ?? [],
    })),
  );
}

async function ensureContentTypes(spaceID) {
  const list = await api("GET", `/mgmt/v1/spaces/${spaceID}/content-types`);
  const existing = new Map((list.content_types ?? []).map((ct) => [ct.slug, ct]));
  const ids = new Map();
  for (const type of TYPES) {
    const current = existing.get(type.slug);
    if (current === undefined) {
      const created = await api("POST", `/mgmt/v1/spaces/${spaceID}/content-types`, type);
      ids.set(type.slug, created.id);
      console.log(`created content type ${type.slug}`);
      continue;
    }
    ids.set(type.slug, current.id);
    if (normalizeSchema(current.schema) === normalizeSchema(type.schema)) {
      console.log(`content type ${type.slug} up to date`);
      continue;
    }
    // Schema drifted (e.g. a space seeded by an older script) — upgrade it.
    await api("PUT", `/mgmt/v1/spaces/${spaceID}/content-types/${current.id}`, {
      name: type.name,
      schema: type.schema,
    });
    console.log(`updated content type ${type.slug}`);
  }
  return ids;
}

async function ensureAsset(spaceID, filename, width, height, from, to) {
  const search = filename.replace(/\.png$/, "");
  const list = await api("GET", `/mgmt/v1/spaces/${spaceID}/assets?search=${encodeURIComponent(search)}`);
  const existing = (list.assets ?? []).find((a) => a.filename === filename);
  if (existing) {
    console.log(`asset ${filename} exists`);
    return existing.url;
  }
  const form = new FormData();
  form.append("file", new Blob([await makePNG(width, height, from, to)], { type: "image/png" }), filename);
  const created = await api("POST", `/mgmt/v1/spaces/${spaceID}/assets`, form);
  console.log(`uploaded asset ${filename} (${created.id})`);
  return created.url;
}

// Creates the story if missing; otherwise PUTs the seeded content so older
// spaces are rebuilt to the current demo layout. Duplicate slug = success
// [B13]; folders are never mutated once they exist.
async function ensureStory(spaceID, { name, slug, parentID, contentTypeID, isFolder, content }) {
  const list = await api("GET", `/mgmt/v1/spaces/${spaceID}/stories?folder=${parentID ?? "root"}&per_page=100`);
  const existing = (list.stories ?? []).find((s) => s.slug === slug);
  if (existing) {
    if (isFolder) {
      console.log(`folder ${slug} exists (${existing.id})`);
      return existing.id;
    }
    await api("PUT", `/mgmt/v1/spaces/${spaceID}/stories/${existing.id}`, { name, content });
    console.log(`story ${slug} exists (${existing.id}) — content rebuilt`);
    return existing.id;
  }
  const created = await api("POST", `/mgmt/v1/spaces/${spaceID}/stories`, {
    name,
    slug,
    parent_id: parentID ?? null,
    is_folder: isFolder === true,
    content_type_id: contentTypeID ?? null,
    content,
  });
  console.log(`created ${isFolder ? "folder" : "story"} ${slug} (${created.id})`);
  return created.id;
}

function homeContent(images) {
  return {
    title: "Home",
    title__i18n__de: "Startseite",
    body: [
      {
        component: "hero",
        headline: "Content, your way",
        headline__i18n__de: "Content, wie du ihn willst",
        tagline:
          "edigo is an open, self-hostable headless CMS with a visual editor — model typed components, deliver them fast, edit them live.",
        tagline__i18n__de:
          "edigo ist ein offenes, selbst gehostetes Headless-CMS mit visuellem Editor — typisierte Komponenten modellieren, schnell ausliefern, live bearbeiten.",
        image: images.hero,
        cta_label: "Read the blog",
        cta_label__i18n__de: "Zum Blog",
        cta_link: "/blog",
        secondary_cta_label: "How images work",
        secondary_cta_label__i18n__de: "So funktionieren Bilder",
        secondary_cta_link: "/blog/inside-the-image-pipeline",
      },
      {
        component: "feature-grid",
        heading: "Why teams pick edigo",
        heading__i18n__de: "Warum Teams edigo wählen",
        features: [
          {
            component: "feature",
            icon: "🧩",
            title: "Typed components",
            title__i18n__de: "Typisierte Komponenten",
            body: "Model content as nestable, schema-validated bloks — the structure is part of the contract.",
            body__i18n__de:
              "Modelliere Inhalte als verschachtelbare, schema-validierte Bloks — die Struktur ist Teil des Vertrags.",
          },
          {
            component: "feature",
            icon: "⚡",
            title: "Fast delivery API",
            title__i18n__de: "Schnelle Delivery-API",
            body: "Published content ships over a token-scoped read API built for caching and speed.",
            body__i18n__de:
              "Veröffentlichte Inhalte kommen über eine token-basierte Read-API, gebaut für Caching und Tempo.",
          },
          {
            component: "feature",
            icon: "🖥️",
            title: "Visual editing",
            title__i18n__de: "Visuelles Bearbeiten",
            body: "Edit pages live inside your own frontend with click-to-select and instant preview.",
            body__i18n__de:
              "Bearbeite Seiten live im eigenen Frontend — mit Click-to-Select und sofortiger Vorschau.",
          },
        ],
      },
      {
        component: "quote",
        text: "We replaced a tangle of page builders with one content model. The editors got a visual editor; the developers got their frontend back.",
        text__i18n__de:
          "Wir haben ein Wirrwarr aus Page-Buildern durch ein Content-Modell ersetzt. Die Redaktion bekam einen visuellen Editor, die Entwickler ihr Frontend zurück.",
        attribution: "Alex M., Head of Engineering",
      },
      {
        component: "text-section",
        heading: "Built-in image pipeline",
        heading__i18n__de: "Integrierte Bild-Pipeline",
        body: "Asset URLs accept w/h/fit/q/format=auto query params — modern formats at the right size, straight from the delivery API, no build step required.",
        body__i18n__de:
          "Asset-URLs akzeptieren die Query-Parameter w/h/fit/q/format=auto — moderne Formate in der richtigen Größe, direkt aus der Delivery-API, ganz ohne Build-Schritt.",
      },
      {
        component: "cta",
        heading: "Run it yourself in minutes",
        heading__i18n__de: "In Minuten selbst betreiben",
        body: "One docker compose up gives you the CMS, the studio and this demo — batteries included.",
        body__i18n__de: "Ein docker compose up liefert CMS, Studio und diese Demo — alles inklusive.",
        button_label: "Get started",
        button_label__i18n__de: "Loslegen",
        button_link: "/blog/launching-edigo",
      },
    ],
  };
}

function postContents(images) {
  return [
    {
      slug: "launching-edigo",
      name: "Launching edigo",
      content: {
        title: "Launching edigo 1.0",
        title__i18n__de: "edigo 1.0 ist da",
        excerpt:
          "Why we built an open, self-hostable headless CMS — and what ships in the first release.",
        excerpt__i18n__de:
          "Warum wir ein offenes, selbst gehostetes Headless-CMS gebaut haben — und was im ersten Release steckt.",
        cover: images.cover1,
        body: [
          {
            component: "text-section",
            heading: "Everything in one box",
            heading__i18n__de: "Alles in einer Box",
            body: "edigo 1.0 ships the CMS, a management studio, a React SDK and this demo site as one compose stack. Content types, stories, assets, webhooks, tokens — all self-hosted, all yours.",
            body__i18n__de:
              "edigo 1.0 liefert das CMS, ein Management-Studio, ein React-SDK und diese Demo-Seite als einen Compose-Stack. Content-Typen, Stories, Assets, Webhooks, Tokens — alles selbst gehostet, alles deins.",
          },
          {
            component: "quote",
            text: "Owning the whole stack — content model, delivery and editing — changes how a team works.",
            text__i18n__de:
              "Den ganzen Stack zu besitzen — Content-Modell, Auslieferung und Bearbeitung — verändert, wie ein Team arbeitet.",
            attribution: "From the launch notes",
          },
          {
            component: "text-section",
            heading: "What's next",
            heading__i18n__de: "Wie es weitergeht",
            body: "The roadmap after 1.0 focuses on collaboration: presence, richer roles and deeper workflow hooks. Follow this blog for updates.",
            body__i18n__de:
              "Die Roadmap nach 1.0 setzt auf Zusammenarbeit: Presence, feinere Rollen und tiefere Workflow-Hooks. Folge diesem Blog für Updates.",
          },
        ],
      },
    },
    {
      slug: "inside-the-image-pipeline",
      name: "Inside the image pipeline",
      content: {
        title: "Inside the image pipeline",
        title__i18n__de: "Die Bild-Pipeline im Detail",
        excerpt: "How edigo turns one uploaded asset into responsive, modern-format images on the fly.",
        excerpt__i18n__de:
          "Wie edigo aus einem hochgeladenen Asset on-the-fly responsive Bilder in modernen Formaten macht.",
        cover: images.cover2,
        body: [
          {
            component: "text-section",
            heading: "One URL, many renditions",
            heading__i18n__de: "Eine URL, viele Varianten",
            body: "Every asset URL accepts w, h, fit, q and format=auto query parameters. The pipeline resizes and re-encodes on request, so a single upload serves every breakpoint.",
            body__i18n__de:
              "Jede Asset-URL akzeptiert die Query-Parameter w, h, fit, q und format=auto. Die Pipeline skaliert und kodiert auf Anfrage — ein Upload bedient jeden Breakpoint.",
          },
          {
            component: "image",
            image: images.hero,
            caption: "The same asset, resized and re-encoded on request.",
            caption__i18n__de: "Dasselbe Asset, auf Anfrage skaliert und neu kodiert.",
            alt: "Two-tone gradient demo image",
            alt__i18n__de: "Demo-Bild mit zweifarbigem Verlauf",
          },
          {
            component: "text-section",
            heading: "Why srcset matters",
            heading__i18n__de: "Warum srcset wichtig ist",
            body: "This demo renders srcset attributes with 480/768/1280/1920 widths, so browsers pick the smallest sufficient rendition — less bandwidth, faster pages.",
            body__i18n__de:
              "Diese Demo rendert srcset-Attribute mit den Breiten 480/768/1280/1920 — der Browser wählt die kleinste ausreichende Variante: weniger Bandbreite, schnellere Seiten.",
          },
        ],
      },
    },
  ];
}

const spaceID = await ensureSpace();
const types = await ensureContentTypes(spaceID);

const images = {
  hero: baseUrl + (await ensureAsset(spaceID, "demo-hero.png", 1920, 960, [16, 42, 67], [45, 159, 142])),
  cover1: baseUrl + (await ensureAsset(spaceID, "demo-cover-launch.png", 1280, 720, [120, 40, 90], [235, 130, 70])),
  cover2: baseUrl + (await ensureAsset(spaceID, "demo-cover-images.png", 1280, 720, [20, 60, 40], [140, 200, 120])),
};

const homeID = await ensureStory(spaceID, {
  name: "Home",
  slug: "home",
  contentTypeID: types.get("page"),
  content: homeContent(images),
});
await api("PUT", `/mgmt/v1/spaces/${spaceID}/stories/${homeID}/publish`);
console.log("published story home");

const blogFolderID = await ensureStory(spaceID, { name: "Blog", slug: "blog", isFolder: true });
for (const post of postContents(images)) {
  const id = await ensureStory(spaceID, {
    name: post.name,
    slug: post.slug,
    parentID: blogFolderID,
    contentTypeID: types.get("blog-post"),
    content: post.content,
  });
  await api("PUT", `/mgmt/v1/spaces/${spaceID}/stories/${id}/publish`);
  console.log(`published story blog/${post.slug}`);
}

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

if (previewOrigin !== undefined) {
  const origin = previewOrigin.replace(/\/+$/, "");
  const space = await api("GET", `/mgmt/v1/spaces/${spaceID}`);
  // replace ANY existing target for this origin's preview route (regardless
  // of its name — bootstrap and older seeds used different names; a stale
  // duplicate would win the prefix tie-break with an outdated secret)
  const targets = (space.preview_targets ?? []).filter(
    (t) => !t.template.startsWith(`${origin}/api/preview`),
  );
  targets.push({
    name: "demo",
    prefix: "",
    template: `${origin}/api/preview?secret=${previewSecret}&slug=/{slug}`,
  });
  await api("PUT", `/mgmt/v1/spaces/${spaceID}`, {
    name: space.name,
    default_language: space.default_language,
    languages: space.languages,
    preview_targets: targets,
  });
  console.log(`set preview target demo -> ${origin}/api/preview (fresh secret)`);
}

console.log("\nWARNING: the lines below contain secrets (shown once — old demo tokens stay valid until deleted):\n"); // [B13]
console.log(`EDIGO_BASE_URL=${baseUrl}`);
console.log(`EDIGO_DELIVERY_TOKEN=${delivery.token}`);
console.log(`EDIGO_PREVIEW_TOKEN=${preview.token}`);
console.log(`EDIGO_PREVIEW_SECRET=${previewSecret}`);
console.log(`NEXT_PUBLIC_EDIGO_EDITOR_ORIGINS=http://localhost:4000`);
console.log(`\npreview entry: /api/preview?secret=${previewSecret}&slug=/`);
