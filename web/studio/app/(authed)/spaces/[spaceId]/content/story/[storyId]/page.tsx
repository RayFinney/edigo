"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useEffect, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { History } from "lucide-react";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from "@/components/ui/sheet";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { AssetField } from "@/components/asset-picker";
import { StoryForm } from "@/components/story-form/story-form";
import { api, ApiError } from "@/lib/api";
import { useContentTypes, useSpace, useStory } from "@/lib/queries";
import type { StoryNode } from "@/lib/types";

interface Version {
  id: string;
  story_id: string;
  action: string;
  created_by: string;
  created_at: string;
}

export default function StoryEditorPage() {
  const { spaceId, storyId } = useParams<{ spaceId: string; storyId: string }>();
  const queryClient = useQueryClient();
  const space = useSpace(spaceId);
  const story = useStory(spaceId, storyId);
  const types = useContentTypes(spaceId);

  const [name, setName] = useState("");
  const [content, setContent] = useState<Record<string, unknown>>({});
  const [loadedAt, setLoadedAt] = useState("");
  const [language, setLanguage] = useState("");
  const [publishErrors, setPublishErrors] = useState<Record<string, string> | null>(null);

  useEffect(() => {
    if (story.data !== undefined && story.data.updated_at !== loadedAt) {
      setName(story.data.name);
      setContent(story.data.content ?? {});
      setLoadedAt(story.data.updated_at);
    }
  }, [story.data, loadedAt]);

  useEffect(() => {
    if (space.data !== undefined && language === "") setLanguage(space.data.default_language);
  }, [space.data, language]);

  const dirty =
    story.data !== undefined &&
    (name !== story.data.name || JSON.stringify(content) !== JSON.stringify(story.data.content ?? {}));

  useEffect(() => {
    if (!dirty) return;
    const handler = (e: BeforeUnloadEvent) => e.preventDefault();
    window.addEventListener("beforeunload", handler);
    return () => window.removeEventListener("beforeunload", handler);
  }, [dirty]);

  const contentType = useMemo(
    () => (types.data ?? []).find((t) => t.id === story.data?.content_type_id),
    [types.data, story.data],
  );
  const nestableTypes = useMemo(
    () => new Map((types.data ?? []).filter((t) => t.kind === "nestable").map((t) => [t.slug, t])),
    [types.data],
  );

  const invalidate = () => {
    void queryClient.invalidateQueries({ queryKey: ["story", spaceId, storyId] });
    void queryClient.invalidateQueries({ queryKey: ["versions", spaceId, storyId] });
  };

  const save = useMutation({
    mutationFn: () => api<StoryNode>("PUT", `/mgmt/v1/spaces/${spaceId}/stories/${storyId}`, { name, content }),
    onSuccess: (saved) => {
      // own save: keep local state (and focus) — see visual editor (P5)
      setLoadedAt(saved.updated_at);
      setPublishErrors(null);
      invalidate();
      toast.success("Draft saved");
    },
    onError: (err) => {
      if (err instanceof ApiError && err.status === 422 && err.details) setPublishErrors(err.details);
      toast.error(err instanceof ApiError ? err.error : "Save failed");
    },
  });

  const publish = useMutation({
    mutationFn: () => api<StoryNode>("PUT", `/mgmt/v1/spaces/${spaceId}/stories/${storyId}/publish`),
    onSuccess: (published) => {
      setLoadedAt(published.updated_at);
      setPublishErrors(null);
      invalidate();
      toast.success("Published");
    },
    onError: (err) => {
      if (err instanceof ApiError && err.status === 422 && err.details) {
        setPublishErrors(err.details);
        toast.error("Validation failed — see details above the form");
      } else {
        toast.error(err instanceof ApiError ? err.error : "Publish failed");
      }
    },
  });

  const unpublish = useMutation({
    mutationFn: () => api<StoryNode>("PUT", `/mgmt/v1/spaces/${spaceId}/stories/${storyId}/unpublish`),
    onSuccess: (unpublished) => {
      setLoadedAt(unpublished.updated_at);
      invalidate();
      toast.success("Unpublished");
    },
    onError: (err) => toast.error(err instanceof ApiError ? err.error : "Unpublish failed"),
  });

  if (story.data === undefined || space.data === undefined || types.data === undefined) {
    return <p className="text-sm text-muted-foreground">Loading…</p>;
  }
  if (story.data.is_folder) {
    return <p className="text-sm text-muted-foreground">Folders have no content.</p>;
  }

  return (
    <div className="mx-auto max-w-3xl">
      <div className="mb-1 flex items-center gap-2 text-xs text-muted-foreground">
        <span>/{story.data.full_slug}</span>
        {contentType !== undefined ? <Badge variant="outline">{contentType.slug}</Badge> : null}
        <Badge variant={story.data.published_at !== null ? "default" : "secondary"}>
          {story.data.published_at !== null ? "published" : "draft"}
        </Badge>
        {dirty ? <span>· unsaved changes</span> : null}
      </div>
      <div className="mb-4 flex flex-wrap items-center gap-2">
        <Input className="max-w-xs font-medium" value={name} onChange={(e) => setName(e.target.value)} />
        <div className="ml-auto flex items-center gap-2">
          <Button variant="outline" asChild>
            <Link href={`/spaces/${spaceId}/content/story/${storyId}/visual`}>Visual editor</Link>
          </Button>
          <VersionsSheet spaceId={spaceId} storyId={storyId} onRestored={invalidate} />
          <Button variant="outline" onClick={() => unpublish.mutate()} disabled={unpublish.isPending}>
            Unpublish
          </Button>
          <Button variant="outline" onClick={() => publish.mutate()} disabled={publish.isPending || dirty}>
            Publish
          </Button>
          <Button onClick={() => save.mutate()} disabled={save.isPending || !dirty}>
            Save draft
          </Button>
        </div>
      </div>

      {space.data.languages.length > 1 ? (
        <Tabs value={language} onValueChange={setLanguage} className="mb-4">
          <TabsList>
            {space.data.languages.map((lang) => (
              <TabsTrigger key={lang} value={lang}>
                {lang}
                {lang === space.data!.default_language ? " (default)" : ""}
              </TabsTrigger>
            ))}
          </TabsList>
        </Tabs>
      ) : null}

      {publishErrors !== null ? (
        <div className="mb-4 rounded-md border border-destructive/40 bg-destructive/5 p-3">
          <p className="mb-1 text-sm font-medium text-destructive">Validation errors</p>
          <ul className="grid gap-0.5 text-xs text-destructive">
            {Object.entries(publishErrors).map(([key, msg]) => (
              <li key={key}>
                <code>{key}</code>: {msg}
              </li>
            ))}
          </ul>
        </div>
      ) : null}

      {contentType !== undefined ? (
        <StoryForm
          schema={contentType.schema}
          content={content}
          language={language === "" ? space.data.default_language : language}
          defaultLanguage={space.data.default_language}
          nestableTypes={nestableTypes}
          onChange={setContent}
          renderAssetPicker={(value, disabled, onValue) => (
            <AssetField spaceId={spaceId} value={value} disabled={disabled} onValue={onValue} />
          )}
        />
      ) : (
        <p className="text-sm text-destructive">Content type not found.</p>
      )}
      <p className="mt-6 text-xs text-muted-foreground">
        Publish uses the last saved draft — save before publishing. Required fields are enforced at publish.
      </p>
    </div>
  );
}

function VersionsSheet({
  spaceId,
  storyId,
  onRestored,
}: {
  spaceId: string;
  storyId: string;
  onRestored: () => void;
}) {
  const [open, setOpen] = useState(false);
  const versions = useQuery({
    queryKey: ["versions", spaceId, storyId],
    queryFn: async () =>
      (await api<{ versions: Version[] }>("GET", `/mgmt/v1/spaces/${spaceId}/stories/${storyId}/versions?per_page=50`))
        .versions,
    enabled: open,
  });

  const restore = useMutation({
    mutationFn: (versionId: string) =>
      api("POST", `/mgmt/v1/spaces/${spaceId}/stories/${storyId}/versions/${versionId}/restore`),
    onSuccess: () => {
      toast.success("Restored as new draft");
      setOpen(false);
      onRestored();
    },
    onError: (err) => toast.error(err instanceof ApiError ? err.error : "Restore failed"),
  });

  return (
    <Sheet open={open} onOpenChange={setOpen}>
      <SheetTrigger asChild>
        <Button variant="outline" size="icon">
          <History className="size-4" />
        </Button>
      </SheetTrigger>
      <SheetContent>
        <SheetHeader>
          <SheetTitle>Version history</SheetTitle>
          <SheetDescription>Restoring writes the snapshot as a new draft.</SheetDescription>
        </SheetHeader>
        <div className="grid gap-2 overflow-y-auto px-4 pb-4">
          {versions.isPending && open ? <p className="text-sm text-muted-foreground">Loading…</p> : null}
          {(versions.data ?? []).map((v) => (
            <div key={v.id} className="flex items-center gap-2 rounded-md border px-3 py-2">
              <div className="min-w-0 flex-1">
                <p className="text-sm">
                  <Badge variant={v.action === "publish" ? "default" : "secondary"}>{v.action}</Badge>
                </p>
                <p className="mt-1 truncate text-xs text-muted-foreground">
                  {new Date(v.created_at).toLocaleString()} · {v.created_by}
                </p>
              </div>
              <Button
                variant="outline"
                size="sm"
                disabled={restore.isPending}
                onClick={() => {
                  if (confirm("Restore this version as a new draft?")) restore.mutate(v.id);
                }}
              >
                Restore
              </Button>
            </div>
          ))}
          {versions.data !== undefined && versions.data.length === 0 ? (
            <p className="text-sm text-muted-foreground">No versions yet.</p>
          ) : null}
        </div>
      </SheetContent>
    </Sheet>
  );
}
