"use client";

import { useState } from "react";
import { Plus, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import type { Field } from "@/lib/types";

export interface FieldInputProps {
  field: Field;
  value: unknown;
  disabled: boolean;
  onValue: (value: unknown) => void;
  // injected by the page so the form stays decoupled from the asset library
  renderAssetPicker?: (value: unknown, disabled: boolean, onValue: (v: unknown) => void) => React.ReactNode;
}

// datetime-local <-> RFC3339
function toLocal(value: unknown): string {
  if (typeof value !== "string" || value === "") return "";
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return "";
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

function RichtextInput({ value, disabled, onValue }: { value: unknown; disabled: boolean; onValue: (v: unknown) => void }) {
  const [text, setText] = useState(value === undefined ? "" : JSON.stringify(value, null, 2));
  const [error, setError] = useState<string | null>(null);
  return (
    <div className="grid gap-1">
      <Textarea
        rows={6}
        className="font-mono text-xs"
        value={text}
        disabled={disabled}
        onChange={(e) => setText(e.target.value)}
        onBlur={() => {
          if (text.trim() === "") {
            setError(null);
            onValue(undefined);
            return;
          }
          try {
            onValue(JSON.parse(text)); // [S14] parse errors stay user-facing
            setError(null);
          } catch {
            setError("invalid JSON — not saved");
          }
        }}
        placeholder='richtext document as JSON, e.g. {"type":"doc","content":[…]}'
      />
      {error !== null ? <span className="text-xs text-destructive">{error}</span> : null}
    </div>
  );
}

function ReferenceInput({ value, disabled, onValue }: { value: unknown; disabled: boolean; onValue: (v: unknown) => void }) {
  const ids = Array.isArray(value) ? (value as unknown[]).map(String) : [];
  return (
    <div className="grid gap-1.5">
      {ids.map((id, i) => (
        <div key={i} className="flex gap-1.5">
          <Input
            value={id}
            disabled={disabled}
            placeholder="story uuid"
            onChange={(e) => onValue(ids.map((v, j) => (j === i ? e.target.value : v)))}
          />
          <Button variant="ghost" size="icon" disabled={disabled} onClick={() => {
            const next = ids.filter((_, j) => j !== i);
            onValue(next.length === 0 ? undefined : next);
          }}>
            <X className="size-4" />
          </Button>
        </div>
      ))}
      <Button variant="outline" size="sm" className="w-fit" disabled={disabled} onClick={() => onValue([...ids, ""])}>
        <Plus className="size-4" /> Add reference
      </Button>
    </div>
  );
}

export function FieldInput({ field, value, disabled, onValue, renderAssetPicker }: FieldInputProps) {
  switch (field.type) {
    case "text":
    case "link":
      return (
        <Input
          value={typeof value === "string" ? value : ""}
          disabled={disabled}
          onChange={(e) => onValue(e.target.value === "" ? undefined : e.target.value)}
        />
      );
    case "textarea":
      return (
        <Textarea
          rows={4}
          value={typeof value === "string" ? value : ""}
          disabled={disabled}
          onChange={(e) => onValue(e.target.value === "" ? undefined : e.target.value)}
        />
      );
    case "richtext":
      return <RichtextInput value={value} disabled={disabled} onValue={onValue} />;
    case "number":
      return (
        <Input
          type="number"
          value={typeof value === "number" ? value : ""}
          disabled={disabled}
          onChange={(e) => onValue(e.target.value === "" ? undefined : Number(e.target.value))}
        />
      );
    case "boolean":
      return (
        <Checkbox
          checked={value === true}
          disabled={disabled}
          onCheckedChange={(c) => onValue(c === true ? true : undefined)}
        />
      );
    case "datetime":
      return (
        <Input
          type="datetime-local"
          value={toLocal(value)}
          disabled={disabled}
          onChange={(e) => onValue(e.target.value === "" ? undefined : new Date(e.target.value).toISOString())}
        />
      );
    case "option":
      return (
        <Select
          value={typeof value === "string" ? value : ""}
          disabled={disabled}
          onValueChange={(v) => onValue(v === "" ? undefined : v)}
        >
          <SelectTrigger>
            <SelectValue placeholder="—" />
          </SelectTrigger>
          <SelectContent>
            {(field.options ?? []).map((o) => (
              <SelectItem key={o} value={o}>
                {o}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      );
    case "asset":
      if (renderAssetPicker !== undefined) return <>{renderAssetPicker(value, disabled, onValue)}</>;
      return (
        <Input
          value={typeof value === "string" ? value : ""}
          disabled={disabled}
          placeholder="asset uuid"
          onChange={(e) => onValue(e.target.value === "" ? undefined : e.target.value)}
        />
      );
    case "reference":
      return <ReferenceInput value={value} disabled={disabled} onValue={onValue} />;
    default:
      return <span className="text-xs text-muted-foreground">unsupported field type {field.type}</span>;
  }
}
