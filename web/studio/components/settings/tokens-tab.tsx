"use client";

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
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
import { SecretDialog } from "./secret-dialog";

interface Token {
  id: string;
  name: string;
  grade: "delivery" | "management";
  published_only: boolean;
  created_at: string;
}

export function TokensTab({ spaceId }: { spaceId: string }) {
  const queryClient = useQueryClient();
  const tokens = useQuery({
    queryKey: ["tokens", spaceId],
    queryFn: async () => (await api<{ tokens: Token[] }>("GET", `/mgmt/v1/spaces/${spaceId}/tokens`)).tokens,
  });

  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");
  const [grade, setGrade] = useState<"delivery" | "management">("delivery");
  const [publishedOnly, setPublishedOnly] = useState(true);
  const [secret, setSecret] = useState<string | null>(null);

  const create = useMutation({
    mutationFn: () =>
      api<{ token: string }>("POST", `/mgmt/v1/spaces/${spaceId}/tokens`, {
        name,
        grade,
        published_only: grade === "delivery" ? publishedOnly : false,
      }),
    onSuccess: (res) => {
      setOpen(false);
      setName("");
      setSecret(res.token); // imperative hand-over; not cached [S11]
      void queryClient.invalidateQueries({ queryKey: ["tokens", spaceId] });
    },
    onError: (err) => toast.error(err instanceof ApiError ? err.error : "Create failed"),
  });

  const revoke = useMutation({
    mutationFn: (id: string) => api("DELETE", `/mgmt/v1/spaces/${spaceId}/tokens/${id}`),
    onSuccess: () => {
      toast.success("Token revoked");
      void queryClient.invalidateQueries({ queryKey: ["tokens", spaceId] });
    },
    onError: (err) => toast.error(err instanceof ApiError ? err.error : "Revoke failed"),
  });

  if (tokens.isError) {
    return <p className="text-sm text-muted-foreground">You don't have permission to manage tokens.</p>;
  }

  return (
    <div>
      <div className="mb-3 flex justify-end">
        <Dialog open={open} onOpenChange={setOpen}>
          <DialogTrigger asChild>
            <Button size="sm">New token</Button>
          </DialogTrigger>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>Create API token</DialogTitle>
              <DialogDescription>The token value is shown once after creation.</DialogDescription>
            </DialogHeader>
            <div className="grid gap-4">
              <div className="grid gap-2">
                <Label htmlFor="tk-name">Name</Label>
                <Input id="tk-name" value={name} onChange={(e) => setName(e.target.value)} />
              </div>
              <div className="grid gap-2">
                <Label>Grade</Label>
                <Select value={grade} onValueChange={(v) => setGrade(v as "delivery" | "management")}>
                  <SelectTrigger>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="delivery">delivery — read-only Delivery API</SelectItem>
                    <SelectItem value="management">management — full space read/write</SelectItem>
                  </SelectContent>
                </Select>
              </div>
              {grade === "delivery" ? (
                <label className="flex items-center gap-2 text-sm">
                  <Checkbox checked={publishedOnly} onCheckedChange={(c) => setPublishedOnly(c === true)} />
                  published only (cannot read drafts — the safe choice for public frontends)
                </label>
              ) : null}
            </div>
            <DialogFooter>
              <Button onClick={() => create.mutate()} disabled={create.isPending || !name}>
                Create
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      </div>

      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Name</TableHead>
            <TableHead>Grade</TableHead>
            <TableHead>Drafts</TableHead>
            <TableHead>Created</TableHead>
            <TableHead className="w-24" />
          </TableRow>
        </TableHeader>
        <TableBody>
          {(tokens.data ?? []).map((t) => (
            <TableRow key={t.id}>
              <TableCell className="font-medium">{t.name}</TableCell>
              <TableCell>
                <Badge variant={t.grade === "management" ? "default" : "secondary"}>{t.grade}</Badge>
              </TableCell>
              <TableCell className="text-sm text-muted-foreground">
                {t.grade === "delivery" ? (t.published_only ? "published only" : "drafts readable") : "—"}
              </TableCell>
              <TableCell className="text-sm text-muted-foreground">
                {new Date(t.created_at).toLocaleDateString()}
              </TableCell>
              <TableCell>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => {
                    if (confirm(`Revoke token "${t.name}"? Clients using it stop working immediately.`))
                      revoke.mutate(t.id);
                  }}
                >
                  Revoke
                </Button>
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      {secret !== null ? <SecretDialog title="API token created" secret={secret} onClose={() => setSecret(null)} /> : null}
    </div>
  );
}
