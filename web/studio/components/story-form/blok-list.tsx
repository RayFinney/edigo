"use client";

import { useEffect, useRef, useState } from "react";
import {
  closestCenter,
  DndContext,
  PointerSensor,
  useSensor,
  useSensors,
  type DragEndEvent,
} from "@dnd-kit/core";
import { arrayMove, SortableContext, useSortable, verticalListSortingStrategy } from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { ChevronDown, ChevronRight, GripVertical, Plus, Trash2 } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { FIELD_RE } from "@edigo/bridge";
import { contentValue, MAX_BLOK_DEPTH } from "@/lib/schema";
import type { ContentType, Field } from "@/lib/types";
import { StoryForm } from "./story-form";

type Blok = Record<string, unknown>;

// Stable keys: the server-assigned _uid when present — edits produce NEW
// blok objects (shallow immutable updates), and identity-based keys would
// remount the card on every keystroke, dropping input focus. Only brand-new
// bloks (no _uid until the first save) fall back to object identity.
const blokKeys = new WeakMap<object, string>();
let keyCounter = 0;
function keyOf(blok: Blok): string {
  if (typeof blok._uid === "string" && blok._uid !== "") return blok._uid;
  let key = blokKeys.get(blok);
  if (key === undefined) {
    keyCounter += 1;
    key = `blok-${keyCounter}`;
    blokKeys.set(blok, key);
  }
  return key;
}

export interface BlokListEditorProps {
  field: Field;
  value: Blok[];
  language: string;
  defaultLanguage: string;
  nestableTypes: Map<string, ContentType>;
  depth: number;
  structureLocked: boolean; // non-default language: values editable, structure not
  onChange: (bloks: Blok[]) => void;
  renderAssetPicker?: (value: unknown, disabled: boolean, onValue: (v: unknown) => void) => React.ReactNode;
  selection?: { uid: string; field?: string; nonce: number } | null;
  onHoverBlok?: (uid: string | null) => void;
}

// True when the blok or any nested blok carries the uid (used to auto-expand
// ancestor cards on click-to-select, and by the editor's block panel to find
// the top-level block that owns a canvas selection).
export function containsUid(blok: Blok, uid: string): boolean {
  if (blok._uid === uid) return true;
  for (const key of Object.keys(blok)) {
    const value = blok[key];
    if (!Array.isArray(value)) continue;
    for (const child of value) {
      if (typeof child === "object" && child !== null && !Array.isArray(child) &&
        containsUid(child as Blok, uid)) {
        return true;
      }
    }
  }
  return false;
}

export function BlokListEditor({
  field,
  value,
  language,
  defaultLanguage,
  nestableTypes,
  depth,
  structureLocked,
  onChange,
  renderAssetPicker,
  selection,
  onHoverBlok,
}: BlokListEditorProps) {
  const sensors = useSensors(useSensor(PointerSensor, { activationConstraint: { distance: 4 } }));
  const allowed =
    field.blok_whitelist !== undefined && field.blok_whitelist.length > 0
      ? field.blok_whitelist
      : [...nestableTypes.keys()];

  function onDragEnd(event: DragEndEvent) {
    const { active, over } = event;
    if (over === null || active.id === over.id) return;
    const ids = value.map(keyOf);
    const from = ids.indexOf(String(active.id));
    const to = ids.indexOf(String(over.id));
    if (from === -1 || to === -1) return;
    onChange(arrayMove(value, from, to));
  }

  return (
    <div className="grid gap-2 rounded-md border bg-muted/20 p-2">
      <DndContext sensors={sensors} collisionDetection={closestCenter} onDragEnd={onDragEnd}>
        <SortableContext items={value.map(keyOf)} strategy={verticalListSortingStrategy}>
          {value.map((blok, i) => (
            <BlokCard
              key={keyOf(blok)}
              id={keyOf(blok)}
              blok={blok}
              language={language}
              defaultLanguage={defaultLanguage}
              nestableTypes={nestableTypes}
              depth={depth}
              structureLocked={structureLocked}
              onChange={(next) => {
                // carry the client key across edits of not-yet-saved bloks
                // (no _uid yet) so the card doesn't remount per keystroke
                if (typeof blok._uid !== "string" || blok._uid === "") blokKeys.set(next, keyOf(blok));
                onChange(value.map((b, j) => (j === i ? next : b)));
              }}
              onRemove={() => onChange(value.filter((_, j) => j !== i))}
              renderAssetPicker={renderAssetPicker}
              selection={selection}
              onHoverBlok={onHoverBlok}
            />
          ))}
        </SortableContext>
      </DndContext>
      {value.length === 0 ? <p className="px-1 text-xs text-muted-foreground">no components</p> : null}
      {!structureLocked ? (
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button
              variant="outline"
              size="sm"
              className="w-fit"
              disabled={depth >= MAX_BLOK_DEPTH || allowed.length === 0}
            >
              <Plus className="size-4" /> Add component
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent>
            {allowed.map((slug) => (
              <DropdownMenuItem key={slug} onClick={() => onChange([...value, { component: slug }])}>
                {slug}
              </DropdownMenuItem>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>
      ) : null}
    </div>
  );
}

function BlokCard({
  id,
  blok,
  language,
  defaultLanguage,
  nestableTypes,
  depth,
  structureLocked,
  onChange,
  onRemove,
  renderAssetPicker,
  selection,
  onHoverBlok,
}: {
  id: string;
  blok: Blok;
  language: string;
  defaultLanguage: string;
  nestableTypes: Map<string, ContentType>;
  depth: number;
  structureLocked: boolean;
  onChange: (blok: Blok) => void;
  onRemove: () => void;
  renderAssetPicker?: (value: unknown, disabled: boolean, onValue: (v: unknown) => void) => React.ReactNode;
  selection?: { uid: string; field?: string; nonce: number } | null;
  onHoverBlok?: (uid: string | null) => void;
}) {
  const [expanded, setExpanded] = useState(false);
  const [flash, setFlash] = useState(false);
  const cardRef = useRef<HTMLDivElement | null>(null);
  const { attributes, listeners, setNodeRef, transform, transition } = useSortable({
    id,
    disabled: structureLocked,
  });
  const component = typeof blok.component === "string" ? blok.component : "?";
  const type = nestableTypes.get(component);
  const uid = typeof blok._uid === "string" ? blok._uid : null;

  // Click-to-select: expand when the selected uid lives in this subtree;
  // scroll + flash when this card IS the selection; with a field, focus
  // that field's input once the expansion has painted (retry loop — the
  // wrapper may not exist until React commits the expanded subtree).
  useEffect(() => {
    if (selection == null) return;
    if (containsUid(blok, selection.uid)) setExpanded(true);
    if (uid === selection.uid) {
      cardRef.current?.scrollIntoView({ behavior: "smooth", block: "center" });
      setFlash(true);
      const timers: ReturnType<typeof setTimeout>[] = [setTimeout(() => setFlash(false), 1600)];
      const field = selection.field;
      if (field !== undefined && FIELD_RE.test(field)) {
        // field is regex-validated before entering the selector (P1)
        const selector = `[data-testid="field-${field}"] input, [data-testid="field-${field}"] textarea, [data-testid="field-${field}"] select, [data-testid="field-${field}"] button`;
        const tryFocus = (attempt: number) => {
          const target = cardRef.current?.querySelector<HTMLElement>(selector);
          if (target !== null && target !== undefined) {
            target.focus({ preventScroll: true });
          } else if (attempt < 5) {
            timers.push(setTimeout(() => tryFocus(attempt + 1), 60));
          }
        };
        timers.push(setTimeout(() => tryFocus(0), 30));
      }
      return () => timers.forEach(clearTimeout);
    }
    // blok is intentionally not a dependency: selection identity drives this
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selection?.uid, selection?.field, selection?.nonce]);
  // first text-ish value as the card summary (own-property reads, S14)
  const summary = type?.schema
    .filter((f) => f.type === "text" || f.type === "textarea")
    .map((f) => contentValue(blok, f.name))
    .find((v): v is string => typeof v === "string" && v !== "");

  return (
    <div
      ref={(el) => {
        setNodeRef(el);
        cardRef.current = el;
      }}
      style={{ transform: CSS.Transform.toString(transform), transition }}
      className={`rounded-md border bg-background transition-shadow ${flash ? "ring-2 ring-blue-500" : ""}`}
    >
      <div
        className="flex items-center gap-1.5 px-2 py-1.5"
        onMouseEnter={uid !== null && onHoverBlok !== undefined ? () => onHoverBlok(uid) : undefined}
        onMouseLeave={onHoverBlok !== undefined ? () => onHoverBlok(null) : undefined}
      >
        {!structureLocked ? (
          <button type="button" className="cursor-grab text-muted-foreground" {...attributes} {...listeners}>
            <GripVertical className="size-4" />
          </button>
        ) : null}
        <button type="button" className="flex flex-1 items-center gap-2 text-left" onClick={() => setExpanded(!expanded)}>
          {expanded ? <ChevronDown className="size-4" /> : <ChevronRight className="size-4" />}
          <Badge variant="secondary">{component}</Badge>
          {summary !== undefined ? <span className="truncate text-xs text-muted-foreground">{summary}</span> : null}
        </button>
        {!structureLocked ? (
          <Button variant="ghost" size="icon" className="size-7" onClick={onRemove}>
            <Trash2 className="size-4" />
          </Button>
        ) : null}
      </div>
      {expanded ? (
        <div className="border-t p-3">
          {type !== undefined ? (
            <StoryForm
              schema={type.schema}
              content={blok}
              language={language}
              defaultLanguage={defaultLanguage}
              nestableTypes={nestableTypes}
              depth={depth + 1}
              onChange={(next) => onChange(next)}
              renderAssetPicker={renderAssetPicker}
              selection={selection}
              onHoverBlok={onHoverBlok}
            />
          ) : (
            <p className="text-xs text-destructive">unknown component type "{component}"</p>
          )}
        </div>
      ) : null}
    </div>
  );
}
