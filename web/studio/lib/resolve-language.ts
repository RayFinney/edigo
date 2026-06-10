import type { Field } from "./types";

// Client-side mirror of the server's ResolveLanguage, used to shape the
// editor's draft push: translatable fields are overlaid with their
// `__i18n__<lang>` values and ALL `__i18n__` keys are stripped from the
// output — the strip-all guarantee holds even for unknown components and
// untranslatable fields (V12). Pure: the input is never mutated; reads are
// own-property only; recursion is depth-bounded.

const I18N = "__i18n__";
const MAX_DEPTH = 32;

function own(obj: Record<string, unknown>, key: string): unknown {
  return Object.hasOwn(obj, key) ? obj[key] : undefined;
}

export function resolveLanguage(
  content: Record<string, unknown>,
  rootSchema: Field[],
  schemaOf: (componentSlug: string) => Field[] | undefined,
  language: string,
  defaultLanguage: string,
): Record<string, unknown> {
  return resolveNode(content, rootSchema, schemaOf, language, defaultLanguage, 0);
}

function resolveNode(
  node: Record<string, unknown>,
  schema: Field[] | undefined,
  schemaOf: (componentSlug: string) => Field[] | undefined,
  language: string,
  defaultLanguage: string,
  depth: number,
): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  for (const key of Object.keys(node)) {
    if (key.includes(I18N)) continue; // strip-all guarantee
    out[key] = node[key];
  }
  if (schema === undefined || depth >= MAX_DEPTH) return out;

  for (const field of schema) {
    if (field.translatable === true && language !== defaultLanguage) {
      const translated = own(node, `${field.name}${I18N}${language}`);
      if (translated !== undefined) out[field.name] = translated;
    }
    if (field.type === "bloks") {
      const value = own(node, field.name);
      if (Array.isArray(value)) {
        out[field.name] = value.map((blok) => {
          if (typeof blok !== "object" || blok === null || Array.isArray(blok)) return blok;
          const b = blok as Record<string, unknown>;
          const slug = typeof b.component === "string" ? b.component : "";
          return resolveNode(b, schemaOf(slug), schemaOf, language, defaultLanguage, depth + 1);
        });
      }
    }
  }
  return out;
}
