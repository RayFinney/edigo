"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useEffect, useMemo, useRef, useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ExternalLink, Monitor, Smartphone, Tablet } from "lucide-react";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { AssetField } from "@/components/asset-picker";
import { StoryForm } from "@/components/story-form/story-form";
import { api, ApiError } from "@/lib/api";
import { useEditorBridge } from "@/lib/editor-bridge";
import { useEditLock } from "@/lib/use-edit-lock";
import { resolvePreviewUrl } from "@/lib/preview";
import { useContentTypes, useSpace, useStory } from "@/lib/queries";
import { resolveLanguage } from "@/lib/resolve-language";
import type { StoryNode } from "@/lib/types";
import { cn } from "@/lib/utils";

const VIEWPORTS = [
  { key: "sm", label: "mobile", icon: Smartphone, className: "w-[390px]" },
  { key: "md", label: "tablet", icon: Tablet, className: "w-[768px]" },
  { key: "full", label: "desktop", icon: Monitor, className: "w-full" },
];

export default function VisualEditorPage() {
  const { spaceId, storyId } = useParams<{ spaceId: string; storyId: string }>();
  const queryClient = useQueryClient();
  const space = useSpace(spaceId);
  const story = useStory(spaceId, storyId);
  const types = useContentTypes(spaceId);

  const [name, setName] = useState("");
  const [content, setContent] = useState<Record<string, unknown>>({});
  const [loadedAt, setLoadedAt] = useState("");
  const [language, setLanguage] = useState("");
  const [viewport, setViewport] = useState("full");
  const [selection, setSelection] = useState<{ uid: string; field?: string; nonce: number } | null>(null);
  const [publishErrors, setPublishErrors] = useState<Record<string, string> | null>(null);
  const iframeRef = useRef<HTMLIFrameElement | null>(null);
  const lock = useEditLock(spaceId, storyId);
  const readOnly = lock.state !== "mine";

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

  const contentType = useMemo(
    () => (types.data ?? []).find((t) => t.id === story.data?.content_type_id),
    [types.data, story.data],
  );
  const nestableTypes = useMemo(
    () => new Map((types.data ?? []).filter((t) => t.kind === "nestable").map((t) => [t.slug, t])),
    [types.data],
  );

  const preview = useMemo(() => {
    if (space.data === undefined || story.data === undefined) return null;
    return resolvePreviewUrl(space.data.preview_targets ?? [], story.data.full_slug);
  }, [space.data, story.data]);

  const bridge = useEditorBridge({
    iframeRef,
    frameOrigin: preview?.origin ?? null,
    onSelect: (uid, field) => setSelection((s) => ({ uid, field, nonce: (s?.nonce ?? 0) + 1 })),
  });

  // live push: delivery-shaped, language-resolved, debounced 150ms (V12)
  const pushRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  useEffect(() => {
    if (bridge.status !== "connected" || story.data === undefined || contentType === undefined || space.data === undefined) return;
    if (pushRef.current !== null) clearTimeout(pushRef.current);
    const lang = language === "" ? space.data.default_language : language;
    const defaultLang = space.data.default_language;
    pushRef.current = setTimeout(() => {
      const resolved = resolveLanguage(
        content,
        contentType.schema,
        (slug) => nestableTypes.get(slug)?.schema,
        lang,
        defaultLang,
      );
      bridge.pushStory(
        {
          uuid: story.data!.uuid,
          name,
          slug: story.data!.slug,
          full_slug: story.data!.full_slug,
          content_type: contentType.slug,
          content: resolved,
        },
        lang,
      );
    }, 150);
    return () => {
      if (pushRef.current !== null) clearTimeout(pushRef.current);
    };
  }, [bridge, bridge.status, content, name, language, story.data, contentType, nestableTypes, space.data]);

  const invalidate = () => {
    void queryClient.invalidateQueries({ queryKey: ["story", spaceId, storyId] });
    void queryClient.invalidateQueries({ queryKey: ["versions", spaceId, storyId] });
  };

  const save = useMutation({
    mutationFn: () => api<StoryNode>("PUT", `/mgmt/v1/spaces/${spaceId}/stories/${storyId}`, { name, content }),
    onSuccess: (saved) => {
      // Own save: record the new updated_at BEFORE the refetch lands so the
      // load-effect doesn't replace local state (and remount the form,
      // dropping input focus). Foreign changes still reload (P5).
      setLoadedAt(saved.updated_at);
      setPublishErrors(null);
      invalidate();
    },
    onError: (err) => {
      if (err instanceof ApiError && err.status === 422 && err.details) setPublishErrors(err.details);
      toast.error(err instanceof ApiError ? err.error : "Save failed");
    },
  });

  const publish = useMutation({
    mutationFn: async () => {
      if (dirty) await save.mutateAsync();
      return api<StoryNode>("PUT", `/mgmt/v1/spaces/${spaceId}/stories/${storyId}/publish`);
    },
    onSuccess: (published) => {
      setLoadedAt(published.updated_at); // publish bumps updated_at, content unchanged
      setPublishErrors(null);
      invalidate();
      toast.success("Published");
    },
    onError: (err) => {
      if (err instanceof ApiError && err.status === 422 && err.details) setPublishErrors(err.details);
      else toast.error(err instanceof ApiError ? err.error : "Publish failed");
    },
  });

  // autosave: only while holding the lock, 1500 ms after the last change,
  // skipped when nothing changed (V11)
  const dirtyNow =
    story.data !== undefined &&
    (name !== story.data.name || JSON.stringify(content) !== JSON.stringify(story.data.content ?? {}));
  useEffect(() => {
    if (!dirtyNow || readOnly || save.isPending || publish.isPending) return;
    const timer = setTimeout(() => save.mutate(), 1500);
    return () => clearTimeout(timer);
    // mutation objects are stable; content/name drive the debounce
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [content, name, dirtyNow, readOnly]);

  if (story.data === undefined || space.data === undefined || types.data === undefined) {
    return <p className="text-sm text-muted-foreground">Loading…</p>;
  }
  if (story.data.is_folder) return <p className="text-sm text-muted-foreground">Folders have no content.</p>;

  const dirty = dirtyNow;
  const activeViewport = VIEWPORTS.find((v) => v.key === viewport) ?? VIEWPORTS[2];

  return (
    <div className="flex h-[calc(100vh-3rem)] flex-col">
      {lock.state === "locked" ? (
        <div
          className="flex items-center justify-center gap-3 bg-amber-100 px-4 py-1.5 text-sm text-amber-900 dark:bg-amber-950 dark:text-amber-200"
          data-testid="lock-banner"
        >
          <span>
            {lock.lockedBy !== null ? lock.lockedBy.email : "Someone"} is editing this story — your view is
            read-only.
          </span>
          <Button variant="outline" size="sm" onClick={lock.takeover}>
            Take over
          </Button>
        </div>
      ) : null}
      {lock.state === "error" ? (
        <div className="bg-destructive/10 px-4 py-1.5 text-center text-sm text-destructive">
          Could not acquire the edit lock — editing disabled.
        </div>
      ) : null}
      <div className="flex flex-wrap items-center gap-2 border-b px-4 py-2">
        <Link className="text-sm text-muted-foreground hover:underline" href={`/spaces/${spaceId}/content/story/${storyId}`}>
          ← form view
        </Link>
        <span className="font-medium">{name}</span>
        <Badge variant={story.data.published_at !== null ? "default" : "secondary"}>
          {story.data.published_at !== null ? "published" : "draft"}
        </Badge>
        {preview !== null ? (
          <Badge variant="outline" data-testid="bridge-status">
            {bridge.status === "connected" ? "preview connected" : bridge.status === "connecting" ? "connecting…" : "no bridge"}
          </Badge>
        ) : null}
        {space.data.languages.length > 1 ? (
          <Tabs value={language} onValueChange={setLanguage}>
            <TabsList className="h-8">
              {space.data.languages.map((lang) => (
                <TabsTrigger key={lang} value={lang} className="text-xs">
                  {lang}
                </TabsTrigger>
              ))}
            </TabsList>
          </Tabs>
        ) : null}
        <div className="ml-auto flex items-center gap-1">
          {preview !== null ? (
            <>
              {VIEWPORTS.map(({ key, label, icon: Icon }) => (
                <Button
                  key={key}
                  variant={viewport === key ? "secondary" : "ghost"}
                  size="icon"
                  title={label}
                  onClick={() => setViewport(key)}
                >
                  <Icon className="size-4" />
                </Button>
              ))}
              <Button variant="ghost" size="icon" title="open preview in new tab" asChild>
                <a href={preview.url} target="_blank" rel="noreferrer noopener">
                  <ExternalLink className="size-4" />
                </a>
              </Button>
            </>
          ) : null}
          <Button variant="outline" size="sm" onClick={() => publish.mutate()} disabled={publish.isPending || readOnly}>
            Publish
          </Button>
          <Button
            size="sm"
            onClick={() => save.mutate()}
            disabled={save.isPending || !dirty || readOnly}
            data-testid="save-button"
          >
            {save.isPending ? "Saving…" : dirty ? "Save draft" : "Saved"}
          </Button>
        </div>
      </div>

      <div className="flex min-h-0 flex-1">
        <aside className="w-[380px] shrink-0 overflow-y-auto border-r p-4">
          {publishErrors !== null ? (
            <div className="mb-3 rounded-md border border-destructive/40 bg-destructive/5 p-2">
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
            <fieldset disabled={readOnly} className={readOnly ? "opacity-60" : undefined}>
              <StoryForm
                schema={contentType.schema}
                content={content}
                language={language === "" ? space.data.default_language : language}
                defaultLanguage={space.data.default_language}
                nestableTypes={nestableTypes}
                onChange={setContent}
                renderAssetPicker={(value, disabled, onValue) => (
                  <AssetField spaceId={spaceId} value={value} disabled={disabled || readOnly} onValue={onValue} />
                )}
                selection={selection}
                onHoverBlok={(uid) => bridge.highlight(uid)}
              />
            </fieldset>
          ) : (
            <p className="text-sm text-destructive">Content type not found.</p>
          )}
        </aside>
        <div className="flex min-w-0 flex-1 justify-center overflow-auto bg-muted/40 p-4">
          {/* sandbox: the frame needs scripts + its own origin (draft cookie) +
              forms; the security boundary is the cross-origin separation and
              the pinned postMessage channel, not the sandbox itself (V4) */}
          {preview !== null ? (
            <iframe
              ref={iframeRef}
              src={preview.url}
              sandbox="allow-scripts allow-same-origin allow-forms"
              className={cn("h-full rounded-md border bg-white shadow-sm", activeViewport.className)}
              title="preview"
            />
          ) : (
            <div className="m-auto max-w-sm rounded-md border bg-background p-6 text-center">
              <p className="mb-1 text-sm font-medium">No preview target</p>
              <p className="mb-4 text-sm text-muted-foreground">
                Editing works; the live preview needs a URL template covering{" "}
                <code>/{story.data.full_slug}</code>.
              </p>
              <Button variant="outline" size="sm" asChild>
                <Link href={`/spaces/${spaceId}/settings`}>Configure preview targets</Link>
              </Button>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
