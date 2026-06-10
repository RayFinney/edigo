"use client";

import { Badge } from "@/components/ui/badge";
import { Label } from "@/components/ui/label";
import { contentValue, fieldKey, TRANSLATABLE_TYPES } from "@/lib/schema";
import type { ContentType, Field } from "@/lib/types";
import { BlokListEditor } from "./blok-list";
import { FieldInput } from "./field-input";

export interface StoryFormProps {
  schema: Field[];
  content: Record<string, unknown>;
  language: string;
  defaultLanguage: string;
  nestableTypes: Map<string, ContentType>; // slug -> type
  depth?: number;
  onChange: (content: Record<string, unknown>) => void;
  renderAssetPicker?: (value: unknown, disabled: boolean, onValue: (v: unknown) => void) => React.ReactNode;
  fieldErrors?: Record<string, string>;
  // visual-editor wiring (run 7); both default-undefined so the plain form view is untouched
  selection?: { uid: string; field?: string; nonce: number } | null;
  onHoverBlok?: (uid: string | null) => void;
}

// Schema-driven form. Updates are shallow immutable copies keyed by schema
// field names only — pushed JSON is never deep-merged [S14].
export function StoryForm({
  schema,
  content,
  language,
  defaultLanguage,
  nestableTypes,
  depth = 0,
  onChange,
  renderAssetPicker,
  fieldErrors,
  selection,
  onHoverBlok,
}: StoryFormProps) {
  const isDefaultLang = language === defaultLanguage;

  function setKey(key: string, value: unknown) {
    if (value === undefined) {
      const next = { ...content };
      delete next[key];
      onChange(next);
    } else {
      onChange({ ...content, [key]: value });
    }
  }

  return (
    <div className="grid gap-5">
      {schema.map((field) => {
        const translatable = field.translatable === true && TRANSLATABLE_TYPES.has(field.type);
        const key = fieldKey(field, language, defaultLanguage);
        const value = contentValue(content, key);
        const defaultValue = contentValue(content, field.name);
        // Non-translatable value fields are read-only outside the default
        // language; bloks stay rendered so nested translatable fields can be
        // edited, but structure is locked (see BlokListEditor).
        const valueDisabled = !isDefaultLang && !translatable && field.type !== "bloks";
        const untranslated = !isDefaultLang && translatable && value === undefined;

        return (
          <div key={field.name} className="grid gap-1.5" data-testid={`field-${field.name}`}>
            <div className="flex items-center gap-2">
              <Label className="text-sm">{field.name}</Label>
              <span className="text-xs text-muted-foreground">{field.type}</span>
              {field.required === true ? <span className="text-xs text-destructive">*</span> : null}
              {translatable ? <Badge variant="outline">i18n</Badge> : null}
              {untranslated ? <Badge variant="secondary">untranslated — falls back</Badge> : null}
            </div>
            {field.type === "bloks" ? (
              <BlokListEditor
                field={field}
                value={Array.isArray(defaultValue) ? (defaultValue as Record<string, unknown>[]) : []}
                language={language}
                defaultLanguage={defaultLanguage}
                nestableTypes={nestableTypes}
                depth={depth}
                structureLocked={!isDefaultLang}
                onChange={(bloks) => setKey(field.name, bloks.length === 0 ? undefined : bloks)}
                renderAssetPicker={renderAssetPicker}
                selection={selection}
                onHoverBlok={onHoverBlok}
              />
            ) : (
              <FieldInput
                field={field}
                value={value}
                disabled={valueDisabled}
                onValue={(v) => setKey(key, v)}
                renderAssetPicker={renderAssetPicker}
              />
            )}
            {untranslated && typeof defaultValue === "string" && defaultValue !== "" ? (
              <span className="truncate text-xs text-muted-foreground">{defaultLanguage}: {defaultValue}</span>
            ) : null}
            {fieldErrors?.[field.name] !== undefined ? (
              <span className="text-xs text-destructive">{fieldErrors[field.name]}</span>
            ) : null}
          </div>
        );
      })}
      {schema.length === 0 ? (
        <p className="text-sm text-muted-foreground">This type has no fields yet.</p>
      ) : null}
    </div>
  );
}
