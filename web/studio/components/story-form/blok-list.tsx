"use client";

import { useState } from "react";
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
import { MAX_BLOK_DEPTH } from "@/lib/schema";
import type { ContentType, Field } from "@/lib/types";
import { StoryForm } from "./story-form";

type Blok = Record<string, unknown>;

// Stable client-side keys by object identity — bloks may not carry extra
// keys (the server rejects unknown content keys), so identity is the anchor.
const blokKeys = new WeakMap<object, string>();
let keyCounter = 0;
function keyOf(blok: object): string {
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
              onChange={(next) => onChange(value.map((b, j) => (j === i ? next : b)))}
              onRemove={() => onChange(value.filter((_, j) => j !== i))}
              renderAssetPicker={renderAssetPicker}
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
}) {
  const [expanded, setExpanded] = useState(false);
  const { attributes, listeners, setNodeRef, transform, transition } = useSortable({
    id,
    disabled: structureLocked,
  });
  const component = typeof blok.component === "string" ? blok.component : "?";
  const type = nestableTypes.get(component);
  // first text-ish value as the card summary
  const summary = type?.schema
    .filter((f) => f.type === "text" || f.type === "textarea")
    .map((f) => blok[f.name])
    .find((v): v is string => typeof v === "string" && v !== "");

  return (
    <div
      ref={setNodeRef}
      style={{ transform: CSS.Transform.toString(transform), transition }}
      className="rounded-md border bg-background"
    >
      <div className="flex items-center gap-1.5 px-2 py-1.5">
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
            />
          ) : (
            <p className="text-xs text-destructive">unknown component type "{component}"</p>
          )}
        </div>
      ) : null}
    </div>
  );
}
