"use client";

// Lazy drill-down folder picker used by the move dialog [S25]. Browses one
// level at a time; "Move here" selects the current location.

import { useState } from "react";
import { ChevronRight, CornerLeftUp, Folder } from "lucide-react";
import { Button } from "@/components/ui/button";
import { useStories } from "@/lib/queries";

interface Crumb {
  id: string;
  name: string;
}

export function FolderPicker({
  spaceId,
  excludeId,
  onSelect,
  busy,
}: {
  spaceId: string;
  excludeId?: string;
  onSelect: (parentId: string | null) => void;
  busy?: boolean;
}) {
  const [path, setPath] = useState<Crumb[]>([]);
  const current = path.length > 0 ? path[path.length - 1] : null;
  const listing = useStories(spaceId, current?.id ?? "root");
  const folders = (listing.data?.pages ?? [])
    .flatMap((p) => p.stories)
    .filter((s) => s.is_folder && s.id !== excludeId);

  return (
    <div className="grid gap-2">
      <div className="flex items-center gap-1 text-sm text-muted-foreground">
        <button type="button" className="hover:underline" onClick={() => setPath([])}>
          root
        </button>
        {path.map((c, i) => (
          <span key={c.id} className="flex items-center gap-1">
            <ChevronRight className="size-3" />
            <button type="button" className="hover:underline" onClick={() => setPath(path.slice(0, i + 1))}>
              {c.name}
            </button>
          </span>
        ))}
      </div>
      <div className="max-h-48 overflow-y-auto rounded-md border">
        {current !== null ? (
          <button
            type="button"
            className="flex w-full items-center gap-2 px-3 py-1.5 text-sm hover:bg-accent"
            onClick={() => setPath(path.slice(0, -1))}
          >
            <CornerLeftUp className="size-4" /> ..
          </button>
        ) : null}
        {folders.map((f) => (
          <button
            key={f.id}
            type="button"
            className="flex w-full items-center gap-2 px-3 py-1.5 text-sm hover:bg-accent"
            onClick={() => setPath([...path, { id: f.id, name: f.name }])}
          >
            <Folder className="size-4" /> {f.name}
          </button>
        ))}
        {folders.length === 0 ? (
          <p className="px-3 py-2 text-xs text-muted-foreground">no subfolders</p>
        ) : null}
      </div>
      <Button onClick={() => onSelect(current?.id ?? null)} disabled={busy}>
        Move here {current !== null ? `(${current.name})` : "(root)"}
      </Button>
    </div>
  );
}
