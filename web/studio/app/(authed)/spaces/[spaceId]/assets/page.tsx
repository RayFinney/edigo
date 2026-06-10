"use client";

import { useParams } from "next/navigation";
import { useRef, useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import { AssetBrowser, isPreviewable } from "@/components/asset-browser";
import { api, ApiError } from "@/lib/api";
import { useAssetFolders, useSpace } from "@/lib/queries";
import type { Asset } from "@/lib/types";

export default function AssetsPage() {
  const { spaceId } = useParams<{ spaceId: string }>();
  const queryClient = useQueryClient();
  const [detail, setDetail] = useState<Asset | null>(null);
  const fileInput = useRef<HTMLInputElement>(null);
  const [uploadFolder, setUploadFolder] = useState<string | null>(null);
  const [uploading, setUploading] = useState(false);

  const invalidateAssets = () => void queryClient.invalidateQueries({ queryKey: ["assets", spaceId] });

  async function uploadFiles(files: FileList) {
    setUploading(true);
    let ok = 0;
    for (const file of Array.from(files)) {
      const form = new FormData();
      if (uploadFolder !== null) form.append("folder_id", uploadFolder);
      form.append("file", file, file.name);
      try {
        await api("POST", `/mgmt/v1/spaces/${spaceId}/assets`, form);
        ok += 1;
      } catch (err) {
        toast.error(
          err instanceof ApiError
            ? err.status === 413
              ? `${file.name}: too large`
              : `${file.name}: ${err.error}`
            : `${file.name}: upload failed`,
        );
      }
    }
    setUploading(false);
    if (ok > 0) {
      toast.success(`Uploaded ${ok} file${ok === 1 ? "" : "s"}`);
      invalidateAssets();
    }
  }

  return (
    <div className="mx-auto max-w-5xl">
      <div className="mb-4 flex items-center justify-between">
        <h1 className="text-xl font-semibold">Assets</h1>
        <NewFolderDialog spaceId={spaceId} />
      </div>
      <input
        ref={fileInput}
        type="file"
        multiple
        className="hidden"
        onChange={(e) => {
          if (e.target.files !== null && e.target.files.length > 0) void uploadFiles(e.target.files);
          e.target.value = "";
        }}
      />
      <AssetBrowser
        spaceId={spaceId}
        onAssetClick={setDetail}
        toolbar={(folderId) => (
          <Button
            disabled={uploading}
            onClick={() => {
              setUploadFolder(folderId);
              fileInput.current?.click();
            }}
          >
            {uploading ? "Uploading…" : "Upload"}
          </Button>
        )}
      />
      {detail !== null ? (
        <AssetDetail
          spaceId={spaceId}
          asset={detail}
          onClose={() => setDetail(null)}
          onChanged={() => {
            invalidateAssets();
            setDetail(null);
          }}
        />
      ) : null}
    </div>
  );
}

function NewFolderDialog({ spaceId }: { spaceId: string }) {
  const queryClient = useQueryClient();
  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");
  const create = useMutation({
    mutationFn: () => api("POST", `/mgmt/v1/spaces/${spaceId}/asset-folders`, { name }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["asset-folders", spaceId] });
      setOpen(false);
      setName("");
    },
    onError: (err) => toast.error(err instanceof ApiError ? err.error : "Create failed"),
  });
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button variant="outline">New folder</Button>
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>New asset folder</DialogTitle>
        </DialogHeader>
        <div className="grid gap-2">
          <Label htmlFor="af-name">Name</Label>
          <Input id="af-name" value={name} onChange={(e) => setName(e.target.value)} />
        </div>
        <DialogFooter>
          <Button onClick={() => create.mutate()} disabled={create.isPending || !name}>
            Create
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function AssetDetail({
  spaceId,
  asset,
  onClose,
  onChanged,
}: {
  spaceId: string;
  asset: Asset;
  onClose: () => void;
  onChanged: () => void;
}) {
  const space = useSpace(spaceId);
  const folders = useAssetFolders(spaceId);
  const [filename, setFilename] = useState(asset.filename);
  const [folderId, setFolderId] = useState<string | null>(asset.folder_id);
  const [alt, setAlt] = useState<Record<string, string>>(asset.alt ?? {});

  const save = useMutation({
    mutationFn: () =>
      api("PUT", `/mgmt/v1/spaces/${spaceId}/assets/${asset.id}`, {
        filename,
        folder_id: folderId,
        alt,
      }),
    onSuccess: () => {
      toast.success("Asset updated");
      onChanged();
    },
    onError: (err) => toast.error(err instanceof ApiError ? err.error : "Update failed"),
  });

  const remove = useMutation({
    mutationFn: () => api("DELETE", `/mgmt/v1/spaces/${spaceId}/assets/${asset.id}`),
    onSuccess: () => {
      toast.success("Asset deleted");
      onChanged();
    },
    onError: (err) => toast.error(err instanceof ApiError ? err.error : "Delete failed"),
  });

  return (
    <Sheet open onOpenChange={(o) => !o && onClose()}>
      <SheetContent className="overflow-y-auto">
        <SheetHeader>
          <SheetTitle className="truncate">{asset.filename}</SheetTitle>
          <SheetDescription>
            {asset.content_type} · {Math.max(1, Math.round(asset.size_bytes / 1024))} KB
            {asset.width !== null && asset.height !== null ? ` · ${asset.width}×${asset.height}` : ""}
          </SheetDescription>
        </SheetHeader>
        <div className="grid gap-4 px-4 pb-4">
          {isPreviewable(asset) ? (
            // eslint-disable-next-line @next/next/no-img-element
            <img src={`${asset.url}?w=640&format=auto`} alt="" className="w-full rounded-md border object-contain" />
          ) : null}
          <div className="grid gap-2">
            <Label>Filename</Label>
            <Input value={filename} onChange={(e) => setFilename(e.target.value)} />
          </div>
          <div className="grid gap-2">
            <Label>Folder</Label>
            <Select
              value={folderId ?? "root"}
              onValueChange={(v) => setFolderId(v === "root" ? null : v)}
            >
              <SelectTrigger>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="root">root</SelectItem>
                {(folders.data ?? []).map((f) => (
                  <SelectItem key={f.id} value={f.id}>
                    {f.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          {(space.data?.languages ?? []).map((lang) => (
            <div key={lang} className="grid gap-2">
              <Label>Alt text ({lang})</Label>
              <Input
                value={alt[lang] ?? ""}
                onChange={(e) => setAlt({ ...alt, [lang]: e.target.value })}
              />
            </div>
          ))}
          <div className="grid gap-2">
            <Label>Public URL (path on the CMS host)</Label>
            <div className="flex gap-2">
              <Input readOnly value={asset.url} className="text-xs" />
              <Button
                variant="outline"
                size="sm"
                onClick={() => {
                  void navigator.clipboard.writeText(asset.url);
                  toast.success("Path copied — prefix with your CMS URL");
                }}
              >
                Copy
              </Button>
            </div>
          </div>
          <div className="flex justify-between pt-2">
            <Button
              variant="destructive"
              onClick={() => {
                if (confirm(`Delete "${asset.filename}"?`)) remove.mutate();
              }}
              disabled={remove.isPending}
            >
              Delete
            </Button>
            <Button onClick={() => save.mutate()} disabled={save.isPending}>
              Save
            </Button>
          </div>
        </div>
      </SheetContent>
    </Sheet>
  );
}
