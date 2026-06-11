// Client-side counterpart of delivery's asset-field resolution, for the
// editor's draft push: the frame must receive the same delivery-shaped ref
// objects ({id, filename, url, alt}) it would get from /cdn — never raw
// asset UUIDs (which render as broken images).

import type { Asset, Field } from "./types";

const MAX_DEPTH = 32;

// Mirror of the server's gate: only UUID-shaped values are asset references;
// legacy strings (e.g. URLs from before a field's type changed) pass through.
const UUID_RE = /^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$/;

export interface AssetRef {
  id: string;
  filename: string;
  url: string;
  alt: string;
}

export function refFor(asset: Asset, language: string, defaultLanguage: string): AssetRef {
  return {
    id: asset.id,
    filename: asset.filename,
    url: asset.url,
    alt: asset.alt?.[language] ?? asset.alt?.[defaultLanguage] ?? "",
  };
}

// Collects every asset-field UUID in the content tree (schema-driven, like
// the server).
export function collectAssetIds(
  content: Record<string, unknown>,
  schema: Field[] | undefined,
  schemaOf: (componentSlug: string) => Field[] | undefined,
  depth = 0,
  out: Set<string> = new Set(),
): Set<string> {
  if (schema === undefined || depth > MAX_DEPTH) return out;
  for (const field of schema) {
    const value = Object.hasOwn(content, field.name) ? content[field.name] : undefined;
    if (field.type === "asset") {
      if (typeof value === "string" && UUID_RE.test(value)) out.add(value);
    } else if (field.type === "bloks" && Array.isArray(value)) {
      for (const item of value) {
        if (typeof item !== "object" || item === null || Array.isArray(item)) continue;
        const blok = item as Record<string, unknown>;
        const slug = typeof blok.component === "string" ? blok.component : "";
        collectAssetIds(blok, schemaOf(slug), schemaOf, depth + 1, out);
      }
    }
  }
  return out;
}

// Returns a copy with asset-field UUIDs replaced by their refs; unknown ids
// (still loading, or deleted) become null — never the raw UUID.
export function substituteAssets(
  content: Record<string, unknown>,
  schema: Field[] | undefined,
  schemaOf: (componentSlug: string) => Field[] | undefined,
  refs: Map<string, AssetRef | null>,
  depth = 0,
): Record<string, unknown> {
  if (schema === undefined || depth > MAX_DEPTH) return content;
  const out = { ...content };
  for (const field of schema) {
    const value = Object.hasOwn(out, field.name) ? out[field.name] : undefined;
    if (field.type === "asset") {
      if (typeof value === "string" && UUID_RE.test(value)) out[field.name] = refs.get(value) ?? null;
    } else if (field.type === "bloks" && Array.isArray(value)) {
      out[field.name] = value.map((item) => {
        if (typeof item !== "object" || item === null || Array.isArray(item)) return item;
        const blok = item as Record<string, unknown>;
        const slug = typeof blok.component === "string" ? blok.component : "";
        return substituteAssets(blok, schemaOf(slug), schemaOf, refs, depth + 1);
      });
    }
  }
  return out;
}
