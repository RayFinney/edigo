"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useEffect, useMemo, useRef, useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ChevronLeft, ChevronRight, ExternalLink, Globe, Monitor, Smartphone, Tablet } from "lucide-react";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { AssetField } from "@/components/asset-picker";
import { BlockPanel } from "@/components/story-form/block-panel";
import { api, ApiError } from "@/lib/api";
import { useEditorBridge } from "@/lib/editor-bridge";
import { useEditLock } from "@/lib/use-edit-lock";
import { resolvePreviewUrl } from "@/lib/preview";
import { useContentTypes, useSpace, useStory } from "@/lib/queries";
import { collectAssetIds, refFor, substituteAssets } from "@/lib/resolve-assets";
import { resolveLanguage } from "@/lib/resolve-language";
import type { Asset, StoryNode } from "@/lib/types";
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
  const [assetRefs, setAssetRefs] = useState<Map<string, Asset | null>>(new Map());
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
      // delivery-shape parity: asset uuids become {id, filename, url, alt}
      // refs (or null while loading) — the frame never sees a raw uuid
      const refs = new Map(
        [...assetRefs.entries()].map(([id, a]) => [id, a === null ? null : refFor(a, lang, defaultLang)] as const),
      );
      const withAssets = substituteAssets(resolved, contentType.schema, (slug) => nestableTypes.get(slug)?.schema, refs);
      bridge.pushStory(
        {
          uuid: story.data!.uuid,
          name,
          slug: story.data!.slug,
          full_slug: story.data!.full_slug,
          content_type: contentType.slug,
          content: withAssets,
        },
        lang,
      );
    }, 150);
    return () => {
      if (pushRef.current !== null) clearTimeout(pushRef.current);
    };
  }, [bridge, bridge.status, content, name, language, story.data, contentType, nestableTypes, space.data, assetRefs]);

  // fetch the asset DTOs the content references (shared query cache with the
  // AssetField); deleted/missing ids pin to null
  useEffect(() => {
    if (contentType === undefined) return;
    const ids = collectAssetIds(content, contentType.schema, (slug) => nestableTypes.get(slug)?.schema);
    for (const id of ids) {
      if (assetRefs.has(id)) continue;
      queryClient
        .fetchQuery({
          queryKey: ["asset", spaceId, id],
          queryFn: () => api<Asset>("GET", `/mgmt/v1/spaces/${spaceId}/assets/${id}`),
        })
        .then((a) => setAssetRefs((prev) => new Map(prev).set(id, a)))
        .catch(() => setAssetRefs((prev) => new Map(prev).set(id, null)));
    }
    // assetRefs growth re-runs harmlessly (has-check short-circuits)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [content, contentType, nestableTypes, spaceId]);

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
      {/* Editor top bar (design-system Studio kit): back · breadcrumb ·
          status badges · languages — devices · save/publish */}
      <div className="flex h-14 flex-wrap items-center gap-2 border-b bg-card px-4">
        <Button variant="ghost" size="icon" title="Back to content" asChild>
          <Link href={`/spaces/${spaceId}/content`}>
            <ChevronLeft className="size-4.5" />
          </Link>
        </Button>
        <div className="flex items-center gap-1.5 text-sm">
          <span className="text-muted-foreground">Content</span>
          <ChevronRight className="size-3.5 text-[var(--text-subtle)]" />
          <input
            className="w-44 rounded-md border border-transparent bg-transparent px-1.5 py-0.5 font-semibold text-[var(--text-strong)] outline-none hover:border-input focus:border-[var(--brand)]"
            value={name}
            onChange={(e) => setName(e.target.value)}
            disabled={readOnly}
            aria-label="Story name"
          />
        </div>
        {dirty ? (
          <Badge className="border-transparent bg-[var(--warning-subtle)] text-[var(--warning-text)]">
            <span className="size-1.5 rounded-full bg-[var(--warning)]" /> Unsaved
          </Badge>
        ) : (
          <Badge
            variant={story.data.published_at !== null ? "default" : "secondary"}
            className={
              story.data.published_at !== null
                ? "border-transparent bg-[var(--success-subtle)] text-[var(--success-text)]"
                : undefined
            }
          >
            {story.data.published_at !== null ? (
              <>
                <span className="size-1.5 rounded-full bg-[var(--success)]" /> Published
              </>
            ) : (
              "Draft"
            )}
          </Badge>
        )}
        {preview !== null ? (
          <Badge variant="outline" data-testid="bridge-status">
            {bridge.status === "connected" ? "preview connected" : bridge.status === "connecting" ? "connecting…" : "no bridge"}
          </Badge>
        ) : null}
        {space.data.languages.length > 1 ? (
          <Tabs value={language} onValueChange={setLanguage}>
            <TabsList className="h-8">
              {space.data.languages.map((lang) => (
                <TabsTrigger key={lang} value={lang} className="font-mono text-xs">
                  {lang}
                </TabsTrigger>
              ))}
            </TabsList>
          </Tabs>
        ) : null}
        <div className="ml-auto flex items-center gap-1">
          {preview !== null ? (
            <>
              <div className="flex items-center gap-0.5 rounded-md bg-[var(--surface-sunken)] p-0.5">
                {VIEWPORTS.map(({ key, label, icon: Icon }) => (
                  <Button
                    key={key}
                    variant={viewport === key ? "secondary" : "ghost"}
                    size="icon"
                    className={cn("size-7", viewport === key && "bg-card shadow-xs")}
                    title={label}
                    onClick={() => setViewport(key)}
                  >
                    <Icon className="size-4" />
                  </Button>
                ))}
              </div>
              <Button variant="ghost" size="icon" title="open preview in new tab" asChild>
                <a href={preview.url} target="_blank" rel="noreferrer noopener">
                  <ExternalLink className="size-4" />
                </a>
              </Button>
              <div className="mx-1 h-6 w-px bg-border" />
            </>
          ) : null}
          <Button
            variant="secondary"
            size="sm"
            onClick={() => save.mutate()}
            disabled={save.isPending || !dirty || readOnly}
            data-testid="save-button"
          >
            {save.isPending ? "Saving…" : dirty ? "Save draft" : "Saved"}
          </Button>
          <Button size="sm" onClick={() => publish.mutate()} disabled={publish.isPending || readOnly}>
            <Globe className="size-4" /> Publish
          </Button>
        </div>
      </div>

      {publishErrors !== null ? (
        <div className="border-b border-destructive/40 bg-destructive/5 px-4 py-2">
          <ul className="grid gap-0.5 text-xs text-destructive">
            {Object.entries(publishErrors).map(([key, msg]) => (
              <li key={key}>
                <code>{key}</code>: {msg}
              </li>
            ))}
          </ul>
        </div>
      ) : null}

      {/* Body: canvas + the right block panel (design: no left nav, list
          that expands into one block's detail) */}
      <div className="flex min-h-0 flex-1">
        <div className="flex min-w-0 flex-1 justify-center overflow-auto bg-[var(--surface-sunken)] p-4">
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
            <div className="m-auto max-w-sm rounded-lg border bg-card p-6 text-center">
              <p className="mb-1 text-sm font-medium">No preview target</p>
              <p className="mb-4 text-sm text-muted-foreground">
                Editing works; the live preview needs a URL template covering{" "}
                <code className="font-mono text-xs">/{story.data.full_slug}</code>.
              </p>
              <Button variant="outline" size="sm" asChild>
                <Link href={`/spaces/${spaceId}/settings`}>Configure preview targets</Link>
              </Button>
            </div>
          )}
        </div>

        {/* Right panel: Blocks list ⇄ block detail */}
        <aside className="flex w-[340px] shrink-0 flex-col border-l bg-card">
          {contentType !== undefined ? (
            <fieldset disabled={readOnly} className={cn("flex min-h-0 flex-1 flex-col", readOnly && "opacity-60")}>
              <BlockPanel
                schema={contentType.schema}
                content={content}
                language={language === "" ? space.data.default_language : language}
                defaultLanguage={space.data.default_language}
                nestableTypes={nestableTypes}
                onChange={setContent}
                selection={selection}
                onHighlight={(uid) => bridge.highlight(uid)}
                renderAssetPicker={(value, disabled, onValue) => (
                  <AssetField spaceId={spaceId} value={value} disabled={disabled || readOnly} onValue={onValue} />
                )}
                readOnly={readOnly}
              />
            </fieldset>
          ) : (
            <p className="p-4 text-sm text-destructive">Content type not found.</p>
          )}
        </aside>
      </div>
    </div>
  );
}
