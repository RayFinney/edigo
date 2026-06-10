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

// Schema-independent deep strip, mirroring the server's resolver: the
// strip-all guarantee must hold below unknown components and non-blok
// containers too (V12). Beyond the depth cap objects collapse to {} rather
// than risk leaking unresolved keys.
function stripI18nDeep(value: unknown, depth: number): unknown {
  if (Array.isArray(value)) return value.map((el) => stripI18nDeep(el, depth + 1));
  if (typeof value !== "object" || value === null) return value;
  const out: Record<string, unknown> = {};
  if (depth >= MAX_DEPTH) return out;
  for (const key of Object.keys(value)) {
    if (key.includes(I18N)) continue; // strip-all guarantee
    out[key] = stripI18nDeep((value as Record<string, unknown>)[key], depth + 1);
  }
  return out;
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
    out[key] = stripI18nDeep(node[key], depth + 1);
  }
  if (schema === undefined || depth >= MAX_DEPTH) return out;

  for (const field of schema) {
    if (field.translatable === true && language !== defaultLanguage) {
      const translated = own(node, `${field.name}${I18N}${language}`);
      // server parity: empty-string translations fall back to the default
      // value rather than previewing as blank (run-7 QA backlog)
      if (translated !== undefined && translated !== "") out[field.name] = stripI18nDeep(translated, depth + 1);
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
