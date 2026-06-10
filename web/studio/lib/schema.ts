import type { Field, FieldType } from "./types";

// Field-type metadata shared by the content-type builder and the story form.

export const FIELD_TYPES: FieldType[] = [
  "text",
  "textarea",
  "richtext",
  "number",
  "boolean",
  "datetime",
  "option",
  "link",
  "asset",
  "bloks",
  "reference",
];

// Value-shaped types that may carry the translatable flag.
export const TRANSLATABLE_TYPES = new Set<FieldType>(["text", "textarea", "richtext", "option", "link"]);

// Mirrors the server's reserved list (S29).
export const RESERVED_FIELD_NAMES = new Set(["component", "_uid", "constructor", "prototype"]);

export const FIELD_NAME_RE = /^[a-z][a-z0-9_]*$/;

export const MAX_SCHEMA_FIELDS = 100;

// Storage key for a field value in a given language (run-1 i18n convention):
// default language uses the bare name, other languages use the __i18n__
// sibling key — only for translatable fields.
export function fieldKey(field: Field, language: string, defaultLanguage: string): string {
  return field.translatable === true && language !== defaultLanguage
    ? `${field.name}__i18n__${language}`
    : field.name;
}

// Own-property read of a content value (S14: content keys never walk the
// prototype chain).
export function contentValue(content: Record<string, unknown>, key: string): unknown {
  return Object.hasOwn(content, key) ? content[key] : undefined;
}

// Maximum blok nesting depth the UI allows adding at (server caps at 32) [S25].
export const MAX_BLOK_DEPTH = 16;

// Client-side UX validation; the server stays authoritative.
export function fieldNameError(name: string, schema: Field[], index: number): string | null {
  if (name === "") return "required";
  if (!FIELD_NAME_RE.test(name)) return "must match [a-z][a-z0-9_]*";
  if (RESERVED_FIELD_NAMES.has(name)) return "reserved name";
  if (name.includes("__i18n__")) return "must not contain __i18n__";
  if (schema.some((f, i) => i !== index && f.name === name)) return "duplicate name";
  return null;
}
