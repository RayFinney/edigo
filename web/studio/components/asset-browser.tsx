"use client";

// Shared asset browser: the library page uses mode="manage" (click opens the
// detail drawer), the picker dialog uses mode="pick" (click selects).
// Previews are plain <img> via the proxied public asset URL — SVG and other
// non-inline-safe types render as extension tiles [S17].

import { useState } from "react";
import { File, Folder } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { useAssetFolders, useAssets } from "@/lib/queries";
import type { Asset } from "@/lib/types";
import { cn } from "@/lib/utils";

export function isPreviewable(a: Asset): boolean {
  return a.content_type.startsWith("image/") && a.content_type !== "image/svg+xml";
}

export function AssetBrowser({
  spaceId,
  onAssetClick,
  toolbar,
}: {
  spaceId: string;
  onAssetClick: (asset: Asset) => void;
  toolbar?: (folderId: string | null) => React.ReactNode;
}) {
  const [folderId, setFolderId] = useState<string | null>(null);
  const [search, setSearch] = useState("");
  const folders = useAssetFolders(spaceId);
  const folderKey = folderId ?? "root";
  const assets = useAssets(spaceId, folderKey, search);
  const items = (assets.data?.pages ?? []).flatMap((p) => p.assets);

  return (
    <div className="flex gap-4">
      <aside className="w-44 shrink-0">
        <p className="mb-1 text-xs font-medium text-muted-foreground">Folders</p>
        <div className="grid gap-0.5">
          <button
            type="button"
            className={cn(
              "flex items-center gap-1.5 rounded px-2 py-1 text-left text-sm hover:bg-accent",
              folderId === null && "bg-accent font-medium",
            )}
            onClick={() => setFolderId(null)}
          >
            <Folder className="size-3.5" /> All / root
          </button>
          {(folders.data ?? []).map((f) => (
            <button
              key={f.id}
              type="button"
              className={cn(
                "flex items-center gap-1.5 rounded px-2 py-1 text-left text-sm hover:bg-accent",
                folderId === f.id && "bg-accent font-medium",
              )}
              onClick={() => setFolderId(f.id)}
            >
              <Folder className="size-3.5" /> {f.name}
            </button>
          ))}
        </div>
      </aside>

      <div className="min-w-0 flex-1">
        <div className="mb-3 flex items-center gap-2">
          <Input
            placeholder="Search assets…"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            className="max-w-xs"
          />
          {toolbar?.(folderId)}
        </div>
        {assets.isPending ? <p className="text-sm text-muted-foreground">Loading…</p> : null}
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4">
          {items.map((a) => (
            <button
              key={a.id}
              type="button"
              className="group overflow-hidden rounded-md border text-left hover:border-ring"
              onClick={() => onAssetClick(a)}
            >
              {isPreviewable(a) ? (
                // eslint-disable-next-line @next/next/no-img-element
                <img
                  src={`${a.url}?w=320&format=auto`}
                  alt=""
                  className="h-28 w-full bg-muted object-cover"
                  loading="lazy"
                />
              ) : (
                <div className="flex h-28 w-full flex-col items-center justify-center gap-1 bg-muted text-muted-foreground">
                  <File className="size-6" />
                  <span className="text-xs uppercase">{a.filename.split(".").pop()}</span>
                </div>
              )}
              <div className="px-2 py-1.5">
                <p className="truncate text-xs font-medium">{a.filename}</p>
                <p className="text-xs text-muted-foreground">
                  {a.width !== null && a.height !== null ? `${a.width}×${a.height} · ` : ""}
                  {Math.max(1, Math.round(a.size_bytes / 1024))} KB
                </p>
              </div>
            </button>
          ))}
        </div>
        {items.length === 0 && !assets.isPending ? (
          <p className="py-8 text-center text-sm text-muted-foreground">No assets here.</p>
        ) : null}
        {assets.hasNextPage ? (
          <Button variant="outline" size="sm" className="mt-3" onClick={() => void assets.fetchNextPage()}>
            Load more
          </Button>
        ) : null}
      </div>
    </div>
  );
}
