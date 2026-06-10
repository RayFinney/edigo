"use client";

import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ChevronDown, ChevronRight, FileText, Folder, MoreHorizontal } from "lucide-react";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { FolderPicker } from "@/components/folder-picker";
import { api, ApiError } from "@/lib/api";
import { useContentTypes, useStories } from "@/lib/queries";
import type { StoryNode } from "@/lib/types";

type DialogState =
  | { kind: "create"; parentId: string | null }
  | { kind: "rename"; node: StoryNode }
  | { kind: "move"; node: StoryNode }
  | null;

function slugify(s: string): string {
  return s.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "");
}

function folderKeyOf(parentId: string | null): string {
  return parentId ?? "root";
}

export default function ContentTreePage() {
  const { spaceId } = useParams<{ spaceId: string }>();
  const [dialog, setDialog] = useState<DialogState>(null);
  const queryClient = useQueryClient();

  const invalidateFolder = (parentId: string | null) =>
    void queryClient.invalidateQueries({ queryKey: ["stories", spaceId, folderKeyOf(parentId)] });

  const remove = useMutation({
    mutationFn: (node: StoryNode) => api("DELETE", `/mgmt/v1/spaces/${spaceId}/stories/${node.id}`),
    onSuccess: (_, node) => invalidateFolder(node.parent_id),
    onError: (err) =>
      toast.error(
        err instanceof ApiError && err.status === 409
          ? "Folder is not empty."
          : "Delete failed.",
      ),
  });

  return (
    <div className="mx-auto max-w-4xl">
      <div className="mb-4 flex items-center justify-between">
        <h1 className="text-xl font-semibold">Content</h1>
        <Button onClick={() => setDialog({ kind: "create", parentId: null })}>New</Button>
      </div>
      <div className="rounded-md border">
        <FolderChildren
          spaceId={spaceId}
          parentId={null}
          depth={0}
          onAction={setDialog}
          onDelete={(node) => {
            if (confirm(`Delete ${node.is_folder ? "folder" : "story"} "${node.name}"?`)) remove.mutate(node);
          }}
        />
      </div>

      {dialog?.kind === "create" ? (
        <CreateDialog spaceId={spaceId} parentId={dialog.parentId} onClose={() => setDialog(null)} onDone={invalidateFolder} />
      ) : null}
      {dialog?.kind === "rename" ? (
        <RenameDialog spaceId={spaceId} node={dialog.node} onClose={() => setDialog(null)} onDone={invalidateFolder} />
      ) : null}
      {dialog?.kind === "move" ? (
        <MoveDialog spaceId={spaceId} node={dialog.node} onClose={() => setDialog(null)} onDone={(n, dest) => { invalidateFolder(n.parent_id); invalidateFolder(dest); }} />
      ) : null}
    </div>
  );
}

function FolderChildren({
  spaceId,
  parentId,
  depth,
  onAction,
  onDelete,
}: {
  spaceId: string;
  parentId: string | null;
  depth: number;
  onAction: (d: DialogState) => void;
  onDelete: (node: StoryNode) => void;
}) {
  const listing = useStories(spaceId, folderKeyOf(parentId));
  const nodes = (listing.data?.pages ?? []).flatMap((p) => p.stories);

  if (listing.isPending) {
    return <p className="px-3 py-2 text-sm text-muted-foreground">Loading…</p>;
  }
  if (nodes.length === 0 && depth === 0) {
    return <p className="px-3 py-4 text-sm text-muted-foreground">Nothing here yet — create a story or folder.</p>;
  }

  return (
    <>
      {nodes.map((node) => (
        <TreeRow key={node.id} spaceId={spaceId} node={node} depth={depth} onAction={onAction} onDelete={onDelete} />
      ))}
      {listing.hasNextPage ? (
        <button
          type="button"
          className="w-full px-3 py-1.5 text-left text-xs text-muted-foreground hover:bg-accent"
          style={{ paddingLeft: `${depth * 20 + 12}px` }}
          onClick={() => void listing.fetchNextPage()}
        >
          Load more…
        </button>
      ) : null}
    </>
  );
}

function TreeRow({
  spaceId,
  node,
  depth,
  onAction,
  onDelete,
}: {
  spaceId: string;
  node: StoryNode;
  depth: number;
  onAction: (d: DialogState) => void;
  onDelete: (node: StoryNode) => void;
}) {
  const [expanded, setExpanded] = useState(false);

  return (
    <>
      <div
        className="group flex items-center gap-2 border-b px-3 py-1.5 last:border-b-0 hover:bg-accent/50"
        style={{ paddingLeft: `${depth * 20 + 12}px` }}
      >
        {node.is_folder ? (
          <button type="button" onClick={() => setExpanded(!expanded)} className="flex items-center gap-2">
            {expanded ? <ChevronDown className="size-4" /> : <ChevronRight className="size-4" />}
            <Folder className="size-4 text-amber-600" />
          </button>
        ) : (
          <span className="flex items-center gap-2 pl-6">
            <FileText className="size-4 text-blue-600" />
          </span>
        )}
        {node.is_folder ? (
          <span className="text-sm font-medium">{node.name}</span>
        ) : (
          /* the visual editor is the default story view; the form view is the option */
          <Link href={`/spaces/${spaceId}/content/story/${node.id}/visual`} className="text-sm font-medium hover:underline">
            {node.name}
          </Link>
        )}
        <span className="text-xs text-muted-foreground">{node.slug}</span>
        {node.is_folder ? <Badge variant="outline">folder</Badge> : null}
        {!node.is_folder ? (
          <span
            className={`size-2 rounded-full ${node.published_at !== null ? "bg-green-500" : "bg-gray-300 dark:bg-gray-600"}`}
            title={node.published_at !== null ? `published ${new Date(node.published_at).toLocaleString()}` : "never published"}
          />
        ) : null}
        <div className="ml-auto opacity-0 group-hover:opacity-100">
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant="ghost" size="icon" className="size-7">
                <MoreHorizontal className="size-4" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              {node.is_folder ? (
                <DropdownMenuItem onClick={() => onAction({ kind: "create", parentId: node.id })}>
                  New inside
                </DropdownMenuItem>
              ) : null}
              {!node.is_folder ? (
                <DropdownMenuItem asChild>
                  <Link href={`/spaces/${spaceId}/content/story/${node.id}`}>Form view</Link>
                </DropdownMenuItem>
              ) : null}
              <DropdownMenuItem onClick={() => onAction({ kind: "rename", node })}>Rename</DropdownMenuItem>
              <DropdownMenuItem onClick={() => onAction({ kind: "move", node })}>Move</DropdownMenuItem>
              <DropdownMenuItem className="text-destructive" onClick={() => onDelete(node)}>
                Delete
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </div>
      {node.is_folder && expanded ? (
        <FolderChildren spaceId={spaceId} parentId={node.id} depth={depth + 1} onAction={onAction} onDelete={onDelete} />
      ) : null}
    </>
  );
}

function CreateDialog({
  spaceId,
  parentId,
  onClose,
  onDone,
}: {
  spaceId: string;
  parentId: string | null;
  onClose: () => void;
  onDone: (parentId: string | null) => void;
}) {
  const router = useRouter();
  const types = useContentTypes(spaceId);
  const rootTypes = (types.data ?? []).filter((t) => t.kind === "root");
  const [isFolder, setIsFolder] = useState(false);
  const [name, setName] = useState("");
  const [slug, setSlug] = useState("");
  const [typeId, setTypeId] = useState("");
  const [error, setError] = useState<string | null>(null);

  const create = useMutation({
    mutationFn: () =>
      api<StoryNode>("POST", `/mgmt/v1/spaces/${spaceId}/stories`, {
        name,
        slug,
        parent_id: parentId,
        is_folder: isFolder,
        ...(isFolder ? {} : { content_type_id: typeId, content: {} }),
      }),
    onSuccess: (node) => {
      onDone(parentId);
      onClose();
      if (!node.is_folder) router.push(`/spaces/${spaceId}/content/story/${node.id}`);
    },
    onError: (err) =>
      setError(
        err instanceof ApiError
          ? `${err.error}${err.details ? ": " + Object.entries(err.details).map(([k, v]) => `${k} ${v}`).join(", ") : ""}`
          : "create failed",
      ),
  });

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Create {isFolder ? "folder" : "story"}</DialogTitle>
          <DialogDescription>{parentId === null ? "At the root level." : "Inside the selected folder."}</DialogDescription>
        </DialogHeader>
        <div className="grid gap-4">
          <div className="flex gap-2">
            <Button variant={isFolder ? "outline" : "default"} size="sm" onClick={() => setIsFolder(false)}>
              Story
            </Button>
            <Button variant={isFolder ? "default" : "outline"} size="sm" onClick={() => setIsFolder(true)}>
              Folder
            </Button>
          </div>
          <div className="grid gap-2">
            <Label htmlFor="st-name">Name</Label>
            <Input
              id="st-name"
              value={name}
              onChange={(e) => {
                setName(e.target.value);
                setSlug(slugify(e.target.value));
              }}
            />
          </div>
          <div className="grid gap-2">
            <Label htmlFor="st-slug">Slug</Label>
            <Input id="st-slug" value={slug} onChange={(e) => setSlug(e.target.value)} />
          </div>
          {!isFolder ? (
            <div className="grid gap-2">
              <Label>Content type</Label>
              <Select value={typeId} onValueChange={setTypeId}>
                <SelectTrigger>
                  <SelectValue placeholder={rootTypes.length === 0 ? "no root types defined" : "pick a type"} />
                </SelectTrigger>
                <SelectContent>
                  {rootTypes.map((t) => (
                    <SelectItem key={t.id} value={t.id}>
                      {t.name}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
          ) : null}
          {error !== null ? <p className="text-sm text-destructive">{error}</p> : null}
        </div>
        <DialogFooter>
          <Button
            onClick={() => create.mutate()}
            disabled={create.isPending || !name || !slug || (!isFolder && !typeId)}
          >
            Create
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function RenameDialog({
  spaceId,
  node,
  onClose,
  onDone,
}: {
  spaceId: string;
  node: StoryNode;
  onClose: () => void;
  onDone: (parentId: string | null) => void;
}) {
  const [name, setName] = useState(node.name);
  const [error, setError] = useState<string | null>(null);

  const rename = useMutation({
    mutationFn: async () => {
      // PUT needs the content along; fetch the current draft first.
      const full = await api<StoryNode>("GET", `/mgmt/v1/spaces/${spaceId}/stories/${node.id}`);
      return api("PUT", `/mgmt/v1/spaces/${spaceId}/stories/${node.id}`, {
        name,
        content: full.content ?? {},
      });
    },
    onSuccess: () => {
      onDone(node.parent_id);
      onClose();
    },
    onError: (err) => setError(err instanceof ApiError ? err.error : "rename failed"),
  });

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Rename</DialogTitle>
          <DialogDescription>The slug stays unchanged.</DialogDescription>
        </DialogHeader>
        <div className="grid gap-2">
          <Label htmlFor="rn-name">Name</Label>
          <Input id="rn-name" value={name} onChange={(e) => setName(e.target.value)} />
          {error !== null ? <p className="text-sm text-destructive">{error}</p> : null}
        </div>
        <DialogFooter>
          <Button onClick={() => rename.mutate()} disabled={rename.isPending || !name}>
            Rename
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function MoveDialog({
  spaceId,
  node,
  onClose,
  onDone,
}: {
  spaceId: string;
  node: StoryNode;
  onClose: () => void;
  onDone: (node: StoryNode, destination: string | null) => void;
}) {
  const [error, setError] = useState<string | null>(null);
  const move = useMutation({
    mutationFn: (parentId: string | null) =>
      api("PUT", `/mgmt/v1/spaces/${spaceId}/stories/${node.id}/move`, { parent_id: parentId, position: 9999 }),
    onSuccess: (_, parentId) => {
      onDone(node, parentId);
      onClose();
      toast.success("Moved");
    },
    onError: (err) => setError(err instanceof ApiError ? err.error : "move failed"),
  });

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Move "{node.name}"</DialogTitle>
          <DialogDescription>Pick the destination folder. Descendant slugs update automatically.</DialogDescription>
        </DialogHeader>
        <FolderPicker spaceId={spaceId} excludeId={node.id} onSelect={(p) => move.mutate(p)} busy={move.isPending} />
        {error !== null ? <p className="text-sm text-destructive">{error}</p> : null}
      </DialogContent>
    </Dialog>
  );
}
