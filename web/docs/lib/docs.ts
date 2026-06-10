import { readdir, readFile } from "node:fs/promises";
import path from "node:path";

// The docs app renders the repo's docs/ folder (two levels up from web/docs).
const docsRoot = path.resolve(process.cwd(), "..", "..", "docs");

export interface DocPage {
  slug: string[]; // [] = index.md
  file: string; // absolute path, derived from enumeration only
  title: string;
}

// Preferred sidebar order for root pages; anything unlisted sorts after.
const ORDER = [
  "index",
  "getting-started",
  "configuration",
  "content-model",
  "i18n",
  "assets",
  "users-and-roles",
  "webhooks-and-plugins",
  "bridge-protocol",
  "sdk-react",
  "extending",
];

function rank(name: string): number {
  const i = ORDER.indexOf(name);
  return i === -1 ? ORDER.length : i;
}

async function walk(dir: string, prefix: string[]): Promise<DocPage[]> {
  const out: DocPage[] = [];
  const entries = await readdir(dir, { withFileTypes: true });
  for (const entry of entries) {
    if (entry.isDirectory()) {
      out.push(...(await walk(path.join(dir, entry.name), [...prefix, entry.name])));
    } else if (entry.isFile() && entry.name.endsWith(".md")) {
      const base = entry.name.slice(0, -3);
      const slug = prefix.length === 0 && base === "index" ? [] : [...prefix, base];
      const file = path.join(dir, entry.name);
      const text = await readFile(file, "utf8");
      const heading = text.match(/^#\s+(.+)$/m);
      out.push({ slug, file, title: heading ? heading[1].trim() : base });
    }
  }
  return out;
}

export async function listDocs(): Promise<DocPage[]> {
  const pages = await walk(docsRoot, []);
  pages.sort((a, b) => {
    if (a.slug.length !== b.slug.length && (a.slug.length === 0 || b.slug.length === 0)) {
      return a.slug.length - b.slug.length;
    }
    const da = a.slug.slice(0, -1).join("/");
    const db = b.slug.slice(0, -1).join("/");
    if (da !== db) return da.localeCompare(db);
    return rank(a.slug[a.slug.length - 1] ?? "index") - rank(b.slug[b.slug.length - 1] ?? "index");
  });
  return pages;
}

// Slug resolution is allowlist-by-enumeration: the request slug is only ever
// COMPARED against enumerated pages — it is never joined into a filesystem
// path. Anything that doesn't match an enumerated page (traversal attempts
// included) is null -> 404 [B7].
export async function readDoc(slug: string[]): Promise<{ page: DocPage; markdown: string } | null> {
  const key = slug.join("/");
  const page = (await listDocs()).find((p) => p.slug.join("/") === key);
  if (!page) return null;
  if (!page.file.startsWith(docsRoot)) return null; // defense in depth [B7]
  return { page, markdown: await readFile(page.file, "utf8") };
}
