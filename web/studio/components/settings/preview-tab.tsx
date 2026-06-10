"use client";

import { useEffect, useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Plus, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { api, ApiError } from "@/lib/api";
import { prefixError, resolvePreviewUrl, templateError } from "@/lib/preview";
import { useSpace } from "@/lib/queries";
import type { PreviewTarget } from "@/lib/types";

export function PreviewTab({ spaceId }: { spaceId: string }) {
  const queryClient = useQueryClient();
  const space = useSpace(spaceId);
  const [targets, setTargets] = useState<PreviewTarget[]>([]);
  const [loadedAt, setLoadedAt] = useState("");

  useEffect(() => {
    if (space.data !== undefined && space.data.updated_at !== loadedAt) {
      setTargets(space.data.preview_targets ?? []);
      setLoadedAt(space.data.updated_at);
    }
  }, [space.data, loadedAt]);

  const save = useMutation({
    mutationFn: () =>
      api("PUT", `/mgmt/v1/spaces/${spaceId}`, {
        name: space.data!.name,
        default_language: space.data!.default_language,
        languages: space.data!.languages,
        preview_targets: targets,
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["space", spaceId] });
      toast.success("Preview targets saved");
    },
    onError: (err) =>
      toast.error(
        err instanceof ApiError
          ? `${err.error}${err.details ? ": " + Object.entries(err.details).map(([k, v]) => `${k} ${v}`).join(", ") : ""}`
          : "Save failed",
      ),
  });

  if (space.data === undefined) return <p className="text-sm text-muted-foreground">Loading…</p>;

  const dirty = JSON.stringify(targets) !== JSON.stringify(space.data.preview_targets ?? []);
  const hasErrors = targets.some((t) => t.name === "" || templateError(t.template) !== null || prefixError(t.prefix) !== null);

  function patch(i: number, p: Partial<PreviewTarget>) {
    setTargets((ts) => ts.map((t, j) => (j === i ? { ...t, ...p } : t)));
  }

  return (
    <div className="grid gap-3">
      <p className="text-sm text-muted-foreground">
        Preview targets power the visual editor: a URL template per folder subtree (<code>prefix</code>, empty =
        whole space) with <code>{"{slug}"}</code> replaced by the story path. For the demo site:{" "}
        <code className="break-all">http://localhost:3000/api/preview?secret=…&amp;slug=/{"{slug}"}</code>. Note:
        secrets in templates are visible to space members.
      </p>
      {targets.map((t, i) => {
        const example = resolvePreviewUrl([t], "blog/post-1") ?? resolvePreviewUrl([t], t.prefix || "home");
        return (
          <Card key={i}>
            <CardContent className="grid gap-3 pt-4">
              <div className="flex items-end gap-2">
                <div className="grid w-40 gap-1">
                  <Label className="text-xs">Name</Label>
                  <Input value={t.name} onChange={(e) => patch(i, { name: e.target.value })} />
                </div>
                <div className="grid w-40 gap-1">
                  <Label className="text-xs">Folder prefix</Label>
                  <Input value={t.prefix} placeholder="(whole space)" onChange={(e) => patch(i, { prefix: e.target.value })} />
                </div>
                <div className="grid flex-1 gap-1">
                  <Label className="text-xs">URL template</Label>
                  <Input value={t.template} onChange={(e) => patch(i, { template: e.target.value })} />
                </div>
                <Button variant="ghost" size="icon" onClick={() => setTargets((ts) => ts.filter((_, j) => j !== i))}>
                  <Trash2 className="size-4" />
                </Button>
              </div>
              <div className="flex flex-wrap gap-x-4 text-xs">
                {t.name === "" ? <span className="text-destructive">name required</span> : null}
                {prefixError(t.prefix) !== null ? <span className="text-destructive">prefix: {prefixError(t.prefix)}</span> : null}
                {templateError(t.template) !== null ? (
                  <span className="text-destructive">template: {templateError(t.template)}</span>
                ) : example !== null ? (
                  <span className="break-all text-muted-foreground">example: {example.url}</span>
                ) : null}
              </div>
            </CardContent>
          </Card>
        );
      })}
      <div className="flex items-center gap-2">
        <Button
          variant="outline"
          size="sm"
          disabled={targets.length >= 20}
          onClick={() => setTargets((ts) => [...ts, { name: "", prefix: "", template: "" }])}
        >
          <Plus className="size-4" /> Add target
        </Button>
        <Button size="sm" onClick={() => save.mutate()} disabled={save.isPending || !dirty || hasErrors}>
          Save
        </Button>
        {dirty ? <span className="text-xs text-muted-foreground">unsaved changes</span> : null}
      </div>
    </div>
  );
}
