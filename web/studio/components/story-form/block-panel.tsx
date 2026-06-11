"use client";

// The visual editor's right panel, from the edigo design system's Studio kit:
// a compact Blocks list by default that expands into one block's detail
// (fields inspector) with a "← Blocks" affordance to collapse back — freeing
// the rest of the viewport for the canvas.

import { useEffect, useRef, useState } from "react";
import { FIELD_RE } from "@edigo/bridge";
import { Box, ChevronLeft, ChevronRight, Copy, FileText, GripVertical, Layers, Plus, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import type { ContentType, Field } from "@/lib/types";

type Blok = Record<string, unknown>;
import { StoryForm } from "./story-form";
import { containsUid } from "./blok-list";

type Selection = { uid: string; field?: string; nonce: number } | null;

type View =
  | { kind: "list" }
  | { kind: "root" }
  | { kind: "block"; fieldName: string; index: number };

interface Entry {
  fieldName: string;
  index: number;
  blok: Blok;
}

// Deep-clone a blok stripping every _uid so the server assigns fresh ones.
function cloneWithoutUids(value: unknown): unknown {
  if (Array.isArray(value)) return value.map(cloneWithoutUids);
  if (typeof value === "object" && value !== null) {
    const out: Record<string, unknown> = {};
    for (const key of Object.keys(value)) {
      if (key === "_uid") continue;
      out[key] = cloneWithoutUids((value as Record<string, unknown>)[key]);
    }
    return out;
  }
  return value;
}

export function BlockPanel({
  schema,
  content,
  language,
  defaultLanguage,
  nestableTypes,
  onChange,
  selection,
  onHighlight,
  renderAssetPicker,
  readOnly,
}: {
  schema: Field[];
  content: Record<string, unknown>;
  language: string;
  defaultLanguage: string;
  nestableTypes: Map<string, ContentType>;
  onChange: (content: Record<string, unknown>) => void;
  selection: Selection;
  onHighlight: (uid: string | null) => void;
  renderAssetPicker?: (value: unknown, disabled: boolean, onValue: (v: unknown) => void) => React.ReactNode;
  readOnly: boolean;
}) {
  const [view, setView] = useState<View>({ kind: "list" });
  const detailRef = useRef<HTMLDivElement | null>(null);

  const bloksFields = schema.filter((f) => f.type === "bloks");
  const rootFields = schema.filter((f) => f.type !== "bloks");
  const entries: Entry[] = bloksFields.flatMap((field) => {
    const value = content[field.name];
    if (!Array.isArray(value)) return [];
    return value.flatMap((blok, index) =>
      typeof blok === "object" && blok !== null && !Array.isArray(blok)
        ? [{ fieldName: field.name, index, blok: blok as Blok }]
        : [],
    );
  });

  // Canvas click (bridge select) → expand the top-level block that owns the
  // selected uid; the nested expansion/field focus is handled by StoryForm.
  useEffect(() => {
    if (selection === null) return;
    const owner = entries.find((e) => containsUid(e.blok, selection.uid));
    if (owner !== undefined) setView({ kind: "block", fieldName: owner.fieldName, index: owner.index });
    // entries derives from content; selection identity drives the jump
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selection?.uid, selection?.nonce]);

  // When the selection IS the opened top-level block (no wrapping card),
  // focus that field's input here once the detail has painted; nested
  // selections are handled by the card machinery inside StoryForm.
  useEffect(() => {
    const field = selection?.field;
    if (selection === null || field === undefined || !FIELD_RE.test(field)) return;
    const owner = entries.find((e) => e.blok._uid === selection.uid);
    if (owner === undefined) return;
    const selector = `[data-testid="field-${field}"] input, [data-testid="field-${field}"] textarea, [data-testid="field-${field}"] select, [data-testid="field-${field}"] button`;
    const timers: ReturnType<typeof setTimeout>[] = [];
    const tryFocus = (attempt: number) => {
      const target = detailRef.current?.querySelector<HTMLElement>(selector);
      if (target !== null && target !== undefined) target.focus({ preventScroll: true });
      else if (attempt < 5) timers.push(setTimeout(() => tryFocus(attempt + 1), 60));
    };
    timers.push(setTimeout(() => tryFocus(0), 30));
    return () => timers.forEach(clearTimeout);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selection?.uid, selection?.field, selection?.nonce]);

  const typeOf = (blok: Blok) =>
    typeof blok.component === "string" ? nestableTypes.get(blok.component) : undefined;

  function replaceBlok(fieldName: string, index: number, next: Blok | null) {
    const value = content[fieldName];
    if (!Array.isArray(value)) return;
    const list = next === null ? value.filter((_, i) => i !== index) : value.map((b, i) => (i === index ? next : b));
    onChange({ ...content, [fieldName]: list });
  }

  function addBlok(fieldName: string, componentSlug: string) {
    const value = content[fieldName];
    const list = Array.isArray(value) ? [...value, { component: componentSlug }] : [{ component: componentSlug }];
    onChange({ ...content, [fieldName]: list });
    setView({ kind: "block", fieldName, index: list.length - 1 });
  }

  const backToList = () => {
    setView({ kind: "list" });
    onHighlight(null);
  };

  /* ---- expanded: one block's detail ---- */
  if (view.kind === "block") {
    const value = content[view.fieldName];
    const blok = Array.isArray(value) ? (value[view.index] as Blok | undefined) : undefined;
    if (blok === undefined || typeof blok !== "object") {
      // the block vanished (delete/foreign reload) — fall back to the list
      return <BlockListView entries={entries} rootFields={rootFields} bloksFields={bloksFields} nestableTypes={nestableTypes} typeOf={typeOf} onOpen={setView} onAdd={addBlok} onHighlight={onHighlight} readOnly={readOnly} />;
    }
    const type = typeOf(blok);
    return (
      <>
        <button
          type="button"
          onClick={backToList}
          className="flex items-center gap-1.5 border-b bg-[var(--surface-sunken)] px-3.5 py-2.5 text-left text-xs font-semibold text-muted-foreground hover:text-foreground"
        >
          <ChevronLeft className="size-4" /> Blocks
        </button>
        <div className="flex items-center gap-2.5 border-b px-4 py-3">
          <span className="flex size-7 shrink-0 items-center justify-center rounded-[7px] bg-[var(--brand-subtle)]">
            <Box className="size-4 text-[var(--brand)]" />
          </span>
          <div className="min-w-0 flex-1">
            <div className="truncate text-sm font-semibold text-[var(--text-strong)]">{type?.name ?? String(blok.component ?? "?")}</div>
            <div className="truncate font-mono text-[11px] text-muted-foreground">{String(blok.component ?? "")}</div>
          </div>
        </div>
        <div ref={detailRef} className="min-h-0 flex-1 overflow-y-auto p-4">
          {type !== undefined ? (
            <StoryForm
              schema={type.schema}
              content={blok}
              language={language}
              defaultLanguage={defaultLanguage}
              nestableTypes={nestableTypes}
              onChange={(next) => replaceBlok(view.fieldName, view.index, next as Blok)}
              renderAssetPicker={renderAssetPicker}
              selection={selection}
              onHoverBlok={onHighlight}
            />
          ) : (
            <p className="text-sm text-destructive">Unknown component type.</p>
          )}
        </div>
        {!readOnly ? (
          <div className="flex items-center gap-2 border-t p-3">
            <Button
              variant="ghost"
              size="sm"
              onClick={() => {
                const value = content[view.fieldName];
                if (!Array.isArray(value)) return;
                const copy = cloneWithoutUids(blok) as Blok;
                const list = [...value.slice(0, view.index + 1), copy, ...value.slice(view.index + 1)];
                onChange({ ...content, [view.fieldName]: list });
              }}
            >
              <Copy className="size-4" /> Duplicate
            </Button>
            <div className="flex-1" />
            <Button
              variant="ghost"
              size="icon"
              onClick={() => {
                if (confirm(`Delete this ${type?.name ?? "block"}?`)) {
                  replaceBlok(view.fieldName, view.index, null);
                  backToList();
                }
              }}
            >
              <Trash2 className="size-4 text-destructive" />
            </Button>
          </div>
        ) : null}
      </>
    );
  }

  /* ---- expanded: the story's own (non-bloks) fields ---- */
  if (view.kind === "root") {
    return (
      <>
        <button
          type="button"
          onClick={backToList}
          className="flex items-center gap-1.5 border-b bg-[var(--surface-sunken)] px-3.5 py-2.5 text-left text-xs font-semibold text-muted-foreground hover:text-foreground"
        >
          <ChevronLeft className="size-4" /> Blocks
        </button>
        <div className="flex items-center gap-2.5 border-b px-4 py-3">
          <span className="flex size-7 shrink-0 items-center justify-center rounded-[7px] bg-[var(--accent-teal-subtle)]">
            <FileText className="size-4 text-[var(--accent-teal)]" />
          </span>
          <div className="text-sm font-semibold text-[var(--text-strong)]">Story fields</div>
        </div>
        <div className="min-h-0 flex-1 overflow-y-auto p-4">
          <StoryForm
            schema={rootFields}
            content={content}
            language={language}
            defaultLanguage={defaultLanguage}
            nestableTypes={nestableTypes}
            onChange={onChange}
            renderAssetPicker={renderAssetPicker}
          />
        </div>
      </>
    );
  }

  return (
    <BlockListView
      entries={entries}
      rootFields={rootFields}
      bloksFields={bloksFields}
      nestableTypes={nestableTypes}
      typeOf={typeOf}
      onOpen={(v) => {
        setView(v);
        if (v.kind === "block") {
          const value = content[v.fieldName];
          const blok = Array.isArray(value) ? (value[v.index] as Blok | undefined) : undefined;
          const uid = typeof blok?._uid === "string" ? blok._uid : null;
          onHighlight(uid);
        }
      }}
      onAdd={addBlok}
      onHighlight={onHighlight}
      readOnly={readOnly}
    />
  );
}

/* ---- collapsed: the block list ---- */
function BlockListView({
  entries,
  rootFields,
  bloksFields,
  nestableTypes,
  typeOf,
  onOpen,
  onAdd,
  onHighlight,
  readOnly,
}: {
  entries: Entry[];
  rootFields: Field[];
  bloksFields: Field[];
  nestableTypes: Map<string, ContentType>;
  typeOf: (blok: Blok) => ContentType | undefined;
  onOpen: (view: View) => void;
  onAdd: (fieldName: string, componentSlug: string) => void;
  onHighlight: (uid: string | null) => void;
  readOnly: boolean;
}) {
  return (
    <>
      <div className="flex items-center gap-2 border-b px-4 py-3">
        <Layers className="size-4 text-muted-foreground" />
        <span className="flex-1 text-sm font-semibold text-[var(--text-strong)]">Blocks</span>
        <span className="font-mono text-xs text-muted-foreground">{entries.length}</span>
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto p-2.5">
        {rootFields.length > 0 ? (
          <button
            type="button"
            onClick={() => onOpen({ kind: "root" })}
            className="mb-1 flex w-full items-center gap-2.5 rounded-md border border-transparent p-2.5 text-left hover:border-border hover:bg-accent"
          >
            <span className="size-4 shrink-0" />
            <span className="flex size-7 shrink-0 items-center justify-center rounded-[7px] bg-[var(--accent-teal-subtle)]">
              <FileText className="size-4 text-[var(--accent-teal)]" />
            </span>
            <span className="min-w-0 flex-1">
              <span className="block text-sm font-semibold text-[var(--text-strong)]">Story fields</span>
              <span className="block font-mono text-[11px] text-muted-foreground">
                {rootFields.length} field{rootFields.length === 1 ? "" : "s"}
              </span>
            </span>
            <ChevronRight className="size-4 text-muted-foreground" />
          </button>
        ) : null}
        {entries.map((e) => {
          const type = typeOf(e.blok);
          const uid = typeof e.blok._uid === "string" ? e.blok._uid : null;
          return (
            <button
              key={uid ?? `${e.fieldName}-${e.index}`}
              type="button"
              onClick={() => onOpen({ kind: "block", fieldName: e.fieldName, index: e.index })}
              onMouseEnter={() => onHighlight(uid)}
              onMouseLeave={() => onHighlight(null)}
              className="mb-1 flex w-full items-center gap-2.5 rounded-md border border-transparent p-2.5 text-left hover:border-border hover:bg-accent"
              data-testid={`block-row-${String(e.blok.component ?? "")}`}
            >
              <GripVertical className="size-4 shrink-0 text-[var(--text-subtle)]" />
              <span className="flex size-7 shrink-0 items-center justify-center rounded-[7px] bg-[var(--brand-subtle)]">
                <Box className="size-4 text-[var(--brand)]" />
              </span>
              <span className="min-w-0 flex-1">
                <span className="block truncate text-sm font-semibold text-[var(--text-strong)]">
                  {type?.name ?? String(e.blok.component ?? "?")}
                </span>
                <span className="block truncate font-mono text-[11px] text-muted-foreground">
                  {String(e.blok.component ?? "")}
                </span>
              </span>
              <ChevronRight className="size-4 text-muted-foreground" />
            </button>
          );
        })}
        {entries.length === 0 && rootFields.length === 0 ? (
          <p className="px-2 py-3 text-sm text-muted-foreground">This type has no fields.</p>
        ) : null}
      </div>
      {!readOnly && bloksFields.length > 0 ? (
        <div className="border-t p-2.5">
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant="secondary" size="sm" className="w-full">
                <Plus className="size-4" /> Add block
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent className="w-56">
              {bloksFields.map((field) => {
                const allowed =
                  field.blok_whitelist !== undefined && field.blok_whitelist.length > 0
                    ? field.blok_whitelist
                    : [...nestableTypes.keys()];
                return (
                  <div key={field.name}>
                    {bloksFields.length > 1 ? (
                      <DropdownMenuLabel className="font-mono text-[11px]">{field.name}</DropdownMenuLabel>
                    ) : null}
                    {allowed.map((slug) => (
                      <DropdownMenuItem key={slug} onClick={() => onAdd(field.name, slug)}>
                        <Box className="size-4 text-[var(--brand)]" />
                        {nestableTypes.get(slug)?.name ?? slug}
                        <span className="ml-auto font-mono text-[11px] text-muted-foreground">{slug}</span>
                      </DropdownMenuItem>
                    ))}
                  </div>
                );
              })}
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      ) : null}
    </>
  );
}
