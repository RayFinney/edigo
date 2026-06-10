"use client";

// Dialog variant of the asset browser (select mode) + the form-field widget
// the story form injects for `asset` fields.

import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { ImageIcon, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog";
import { api } from "@/lib/api";
import type { Asset } from "@/lib/types";
import { AssetBrowser, isPreviewable } from "./asset-browser";

export function AssetPickerDialog({
  spaceId,
  onPick,
  trigger,
}: {
  spaceId: string;
  onPick: (asset: Asset) => void;
  trigger: React.ReactNode;
}) {
  const [open, setOpen] = useState(false);
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>{trigger}</DialogTrigger>
      <DialogContent className="max-h-[80vh] overflow-y-auto sm:max-w-3xl">
        <DialogHeader>
          <DialogTitle>Pick an asset</DialogTitle>
        </DialogHeader>
        <AssetBrowser
          spaceId={spaceId}
          onAssetClick={(a) => {
            onPick(a);
            setOpen(false);
          }}
        />
      </DialogContent>
    </Dialog>
  );
}

// Form widget for `asset` fields: stores the asset uuid in content, shows a
// thumbnail + filename for the picked asset.
export function AssetField({
  spaceId,
  value,
  disabled,
  onValue,
}: {
  spaceId: string;
  value: unknown;
  disabled: boolean;
  onValue: (v: unknown) => void;
}) {
  const assetId = typeof value === "string" && value !== "" ? value : null;
  const asset = useQuery({
    queryKey: ["asset", spaceId, assetId],
    queryFn: () => api<Asset>("GET", `/mgmt/v1/spaces/${spaceId}/assets/${assetId}`),
    enabled: assetId !== null,
  });

  return (
    <div className="flex items-center gap-2">
      {assetId !== null ? (
        <div className="flex min-w-0 items-center gap-2 rounded-md border px-2 py-1.5">
          {asset.data !== undefined && isPreviewable(asset.data) ? (
            // eslint-disable-next-line @next/next/no-img-element
            <img src={`${asset.data.url}?w=64&format=auto`} alt="" className="size-9 rounded object-cover" />
          ) : (
            <ImageIcon className="size-5 text-muted-foreground" />
          )}
          <span className="truncate text-sm">{asset.data?.filename ?? assetId}</span>
          {!disabled ? (
            <Button variant="ghost" size="icon" className="size-6" onClick={() => onValue(undefined)}>
              <X className="size-3.5" />
            </Button>
          ) : null}
        </div>
      ) : null}
      {!disabled ? (
        <AssetPickerDialog
          spaceId={spaceId}
          onPick={(a) => onValue(a.id)}
          trigger={
            <Button variant="outline" size="sm">
              {assetId !== null ? "Replace" : "Pick asset"}
            </Button>
          }
        />
      ) : null}
    </div>
  );
}
