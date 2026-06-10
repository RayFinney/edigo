"use client";

import { useParams } from "next/navigation";
import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowDown, ArrowUp, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import { api, ApiError } from "@/lib/api";
import { useContentTypes } from "@/lib/queries";
import { FIELD_TYPES, MAX_SCHEMA_FIELDS, TRANSLATABLE_TYPES, fieldNameError } from "@/lib/schema";
import type { ContentType, Field, FieldType } from "@/lib/types";

function coerceDefault(type: FieldType, raw: string): unknown {
  if (raw === "") return undefined;
  if (type === "number") {
    const n = Number(raw);
    return Number.isNaN(n) ? raw : n;
  }
  if (type === "boolean") return raw === "true";
  return raw;
}

export default function SchemaEditorPage() {
  const { spaceId, typeId } = useParams<{ spaceId: string; typeId: string }>();
  const queryClient = useQueryClient();
  const allTypes = useContentTypes(spaceId);

  const type = useQuery({
    queryKey: ["type", spaceId, typeId],
    queryFn: () => api<ContentType>("GET", `/mgmt/v1/spaces/${spaceId}/content-types/${typeId}`),
  });

  const [name, setName] = useState("");
  const [schema, setSchema] = useState<Field[]>([]);
  const [loadedAt, setLoadedAt] = useState("");
  const [serverErrors, setServerErrors] = useState<Record<string, string>>({});

  useEffect(() => {
    if (type.data !== undefined && type.data.updated_at !== loadedAt) {
      setName(type.data.name);
      setSchema(type.data.schema ?? []);
      setLoadedAt(type.data.updated_at);
      setServerErrors({});
    }
  }, [type.data, loadedAt]);

  const save = useMutation({
    mutationFn: () => api<ContentType>("PUT", `/mgmt/v1/spaces/${spaceId}/content-types/${typeId}`, { name, schema }),
    onSuccess: () => {
      setServerErrors({});
      void queryClient.invalidateQueries({ queryKey: ["types", spaceId] });
      void queryClient.invalidateQueries({ queryKey: ["type", spaceId, typeId] });
      toast.success("Schema saved");
    },
    onError: (err) => {
      if (err instanceof ApiError && err.status === 422 && err.details) {
        setServerErrors(err.details);
        toast.error("Validation failed");
      } else {
        toast.error(err instanceof ApiError ? err.error : "Save failed");
      }
    },
  });

  if (type.data === undefined) {
    return <p className="text-sm text-muted-foreground">Loading…</p>;
  }

  const nestableSlugs = (allTypes.data ?? []).filter((t) => t.kind === "nestable").map((t) => t.slug);
  const dirty = name !== type.data.name || JSON.stringify(schema) !== JSON.stringify(type.data.schema ?? []);

  function patchField(i: number, patch: Partial<Field>) {
    setSchema((s) => s.map((f, idx) => (idx === i ? { ...f, ...patch } : f)));
  }

  function moveField(i: number, dir: -1 | 1) {
    setSchema((s) => {
      const j = i + dir;
      if (j < 0 || j >= s.length) return s;
      const next = [...s];
      [next[i], next[j]] = [next[j], next[i]];
      return next;
    });
  }

  return (
    <div className="mx-auto max-w-4xl">
      <div className="mb-4 flex items-center justify-between gap-4">
        <div>
          <h1 className="text-xl font-semibold">{type.data.name}</h1>
          <p className="text-sm text-muted-foreground">
            {type.data.slug} · <Badge variant="secondary">{type.data.kind}</Badge> · slug and kind are immutable
          </p>
        </div>
        <div className="flex items-center gap-2">
          {dirty ? <span className="text-xs text-muted-foreground">unsaved changes</span> : null}
          <Button onClick={() => save.mutate()} disabled={save.isPending || !dirty}>
            Save
          </Button>
        </div>
      </div>

      {serverErrors["schema"] !== undefined ? (
        <p className="mb-2 text-sm text-destructive">{serverErrors["schema"]}</p>
      ) : null}

      <div className="mb-4 grid max-w-sm gap-2">
        <Label htmlFor="ct-name">Type name</Label>
        <Input id="ct-name" value={name} onChange={(e) => setName(e.target.value)} />
      </div>

      <div className="grid gap-3">
        {schema.map((field, i) => {
          const nameErr = fieldNameError(field.name, schema, i) ?? serverErrors[`schema.${i}.name`];
          return (
            <Card key={i}>
              <CardContent className="grid gap-3 pt-4">
                <div className="flex items-end gap-2">
                  <div className="grid flex-1 gap-1">
                    <Label className="text-xs">Field name</Label>
                    <Input value={field.name} onChange={(e) => patchField(i, { name: e.target.value })} />
                    {nameErr !== undefined && nameErr !== null ? (
                      <span className="text-xs text-destructive">{nameErr}</span>
                    ) : null}
                  </div>
                  <div className="grid w-44 gap-1">
                    <Label className="text-xs">Type</Label>
                    <Select
                      value={field.type}
                      onValueChange={(v) => {
                        const t = v as FieldType;
                        patchField(i, {
                          type: t,
                          translatable: TRANSLATABLE_TYPES.has(t) ? field.translatable : undefined,
                          options: t === "option" ? (field.options ?? []) : undefined,
                          blok_whitelist: t === "bloks" ? (field.blok_whitelist ?? []) : undefined,
                          default: undefined,
                        });
                      }}
                    >
                      <SelectTrigger>
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        {FIELD_TYPES.map((t) => (
                          <SelectItem key={t} value={t}>
                            {t}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                    {serverErrors[`schema.${i}.type`] !== undefined ? (
                      <span className="text-xs text-destructive">{serverErrors[`schema.${i}.type`]}</span>
                    ) : null}
                  </div>
                  <Button variant="ghost" size="icon" onClick={() => moveField(i, -1)} disabled={i === 0}>
                    <ArrowUp className="size-4" />
                  </Button>
                  <Button
                    variant="ghost"
                    size="icon"
                    onClick={() => moveField(i, 1)}
                    disabled={i === schema.length - 1}
                  >
                    <ArrowDown className="size-4" />
                  </Button>
                  <Button
                    variant="ghost"
                    size="icon"
                    onClick={() => setSchema((s) => s.filter((_, idx) => idx !== i))}
                  >
                    <Trash2 className="size-4" />
                  </Button>
                </div>

                <div className="flex flex-wrap items-center gap-x-6 gap-y-2">
                  <label className="flex items-center gap-2 text-sm">
                    <Checkbox
                      checked={field.required === true}
                      onCheckedChange={(c) => patchField(i, { required: c === true ? true : undefined })}
                    />
                    required (at publish)
                  </label>
                  <label className="flex items-center gap-2 text-sm">
                    <Checkbox
                      checked={field.translatable === true}
                      disabled={!TRANSLATABLE_TYPES.has(field.type)}
                      onCheckedChange={(c) => patchField(i, { translatable: c === true ? true : undefined })}
                    />
                    translatable
                  </label>
                  <div className="flex items-center gap-2 text-sm">
                    <Label className="text-xs">default</Label>
                    <Input
                      className="h-8 w-40"
                      value={field.default === undefined ? "" : String(field.default)}
                      onChange={(e) => patchField(i, { default: coerceDefault(field.type, e.target.value) })}
                    />
                  </div>
                  {serverErrors[`schema.${i}.default`] !== undefined ? (
                    <span className="text-xs text-destructive">{serverErrors[`schema.${i}.default`]}</span>
                  ) : null}
                </div>

                {field.type === "option" ? (
                  <div className="grid gap-1">
                    <Label className="text-xs">Options (one per line)</Label>
                    <Textarea
                      rows={3}
                      value={(field.options ?? []).join("\n")}
                      onChange={(e) =>
                        patchField(i, { options: e.target.value.split("\n").map((s) => s.trim()).filter(Boolean) })
                      }
                    />
                    {serverErrors[`schema.${i}.options`] !== undefined ? (
                      <span className="text-xs text-destructive">{serverErrors[`schema.${i}.options`]}</span>
                    ) : null}
                  </div>
                ) : null}

                {field.type === "bloks" ? (
                  <div className="grid gap-1">
                    <Label className="text-xs">Allowed components (none selected = any nestable)</Label>
                    <div className="flex flex-wrap gap-3">
                      {nestableSlugs.length === 0 ? (
                        <span className="text-xs text-muted-foreground">no nestable types yet</span>
                      ) : (
                        nestableSlugs.map((slug) => (
                          <label key={slug} className="flex items-center gap-1.5 text-sm">
                            <Checkbox
                              checked={(field.blok_whitelist ?? []).includes(slug)}
                              onCheckedChange={(c) => {
                                const cur = field.blok_whitelist ?? [];
                                patchField(i, {
                                  blok_whitelist:
                                    c === true ? [...cur, slug] : cur.filter((s) => s !== slug),
                                });
                              }}
                            />
                            {slug}
                          </label>
                        ))
                      )}
                    </div>
                    {serverErrors[`schema.${i}.blok_whitelist`] !== undefined ? (
                      <span className="text-xs text-destructive">{serverErrors[`schema.${i}.blok_whitelist`]}</span>
                    ) : null}
                  </div>
                ) : null}
              </CardContent>
            </Card>
          );
        })}
      </div>

      <Button
        variant="outline"
        className="mt-3"
        disabled={schema.length >= MAX_SCHEMA_FIELDS}
        onClick={() => setSchema((s) => [...s, { name: "", type: "text" }])}
      >
        Add field
      </Button>
    </div>
  );
}
