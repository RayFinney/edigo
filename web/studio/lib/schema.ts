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

// Client-side UX validation; the server stays authoritative.
export function fieldNameError(name: string, schema: Field[], index: number): string | null {
  if (name === "") return "required";
  if (!FIELD_NAME_RE.test(name)) return "must match [a-z][a-z0-9_]*";
  if (RESERVED_FIELD_NAMES.has(name)) return "reserved name";
  if (name.includes("__i18n__")) return "must not contain __i18n__";
  if (schema.some((f, i) => i !== index && f.name === name)) return "duplicate name";
  return null;
}
