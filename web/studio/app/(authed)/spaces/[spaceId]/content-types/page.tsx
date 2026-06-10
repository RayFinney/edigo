"use client";

import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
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
  DialogTrigger,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { api, ApiError } from "@/lib/api";
import { useContentTypes } from "@/lib/queries";
import type { ContentType } from "@/lib/types";

export default function ContentTypesPage() {
  const { spaceId } = useParams<{ spaceId: string }>();
  const router = useRouter();
  const queryClient = useQueryClient();
  const types = useContentTypes(spaceId);

  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");
  const [slug, setSlug] = useState("");
  const [kind, setKind] = useState<"root" | "nestable">("root");
  const [error, setError] = useState<string | null>(null);

  const create = useMutation({
    mutationFn: () =>
      api<ContentType>("POST", `/mgmt/v1/spaces/${spaceId}/content-types`, { name, slug, kind, schema: [] }),
    onSuccess: (ct) => {
      void queryClient.invalidateQueries({ queryKey: ["types", spaceId] });
      setOpen(false);
      router.push(`/spaces/${spaceId}/content-types/${ct.id}`);
    },
    onError: (err) => {
      setError(err instanceof ApiError ? `${err.error}${err.details ? ": " + Object.values(err.details).join(", ") : ""}` : "create failed");
    },
  });

  const remove = useMutation({
    mutationFn: (typeId: string) => api("DELETE", `/mgmt/v1/spaces/${spaceId}/content-types/${typeId}`),
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: ["types", spaceId] }),
    onError: (err) => {
      toast.error(
        err instanceof ApiError && err.status === 409
          ? "This type is still used by stories."
          : "Delete failed.",
      );
    },
  });

  return (
    <div className="mx-auto max-w-4xl">
      <div className="mb-4 flex items-center justify-between">
        <h1 className="text-xl font-semibold">Content types</h1>
        <Dialog open={open} onOpenChange={(o) => { setOpen(o); setError(null); }}>
          <DialogTrigger asChild>
            <Button>New type</Button>
          </DialogTrigger>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>Create content type</DialogTitle>
              <DialogDescription>Slug and kind are immutable after creation.</DialogDescription>
            </DialogHeader>
            <div className="grid gap-4">
              <div className="grid gap-2">
                <Label htmlFor="ct-name">Name</Label>
                <Input id="ct-name" value={name} onChange={(e) => {
                  setName(e.target.value);
                  setSlug(e.target.value.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, ""));
                }} />
              </div>
              <div className="grid gap-2">
                <Label htmlFor="ct-slug">Slug</Label>
                <Input id="ct-slug" value={slug} onChange={(e) => setSlug(e.target.value)} />
              </div>
              <div className="grid gap-2">
                <Label>Kind</Label>
                <Select value={kind} onValueChange={(v) => setKind(v as "root" | "nestable")}>
                  <SelectTrigger>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="root">root — addressable stories (pages)</SelectItem>
                    <SelectItem value="nestable">nestable — component for bloks fields</SelectItem>
                  </SelectContent>
                </Select>
              </div>
              {error !== null ? <p className="text-sm text-destructive">{error}</p> : null}
            </div>
            <DialogFooter>
              <Button onClick={() => create.mutate()} disabled={create.isPending || !name || !slug}>
                Create
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      </div>

      {types.isPending ? <p className="text-sm text-muted-foreground">Loading…</p> : null}
      {types.data !== undefined ? (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Name</TableHead>
              <TableHead>Slug</TableHead>
              <TableHead>Kind</TableHead>
              <TableHead>Fields</TableHead>
              <TableHead className="w-24" />
            </TableRow>
          </TableHeader>
          <TableBody>
            {types.data.map((ct) => (
              <TableRow key={ct.id}>
                <TableCell>
                  <Link className="font-medium hover:underline" href={`/spaces/${spaceId}/content-types/${ct.id}`}>
                    {ct.name}
                  </Link>
                </TableCell>
                <TableCell className="text-muted-foreground">{ct.slug}</TableCell>
                <TableCell>
                  <Badge variant={ct.kind === "root" ? "default" : "secondary"}>{ct.kind}</Badge>
                </TableCell>
                <TableCell>{ct.schema.length}</TableCell>
                <TableCell>
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() => {
                      if (confirm(`Delete content type "${ct.name}"?`)) remove.mutate(ct.id);
                    }}
                  >
                    Delete
                  </Button>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      ) : null}
    </div>
  );
}
