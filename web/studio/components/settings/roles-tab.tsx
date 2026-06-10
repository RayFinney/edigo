"use client";

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Plus, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { api, ApiError } from "@/lib/api";
import { RBAC_ACTIONS } from "@/lib/catalog";
import { useContentTypes } from "@/lib/queries";

export interface Rule {
  actions: string[];
  path_prefix?: string;
  content_types?: string[];
}

export interface Role {
  id: string;
  name: string;
  rules: Rule[];
}

export function useRoles(spaceId: string, enabled = true) {
  return useQuery({
    queryKey: ["roles", spaceId],
    queryFn: async () => (await api<{ roles: Role[] }>("GET", `/mgmt/v1/spaces/${spaceId}/roles`)).roles,
    enabled,
  });
}

function ruleSummary(rule: Rule): string {
  let s = rule.actions.join(", ");
  if (rule.path_prefix !== undefined && rule.path_prefix !== "") s += ` @ /${rule.path_prefix}`;
  if (rule.content_types !== undefined && rule.content_types.length > 0) s += ` [${rule.content_types.join(", ")}]`;
  return s;
}

export function RolesTab({ spaceId }: { spaceId: string }) {
  const queryClient = useQueryClient();
  const roles = useRoles(spaceId);
  const [editing, setEditing] = useState<Role | "new" | null>(null);

  const remove = useMutation({
    mutationFn: (id: string) => api("DELETE", `/mgmt/v1/spaces/${spaceId}/roles/${id}`),
    onSuccess: () => {
      toast.success("Role deleted");
      void queryClient.invalidateQueries({ queryKey: ["roles", spaceId] });
    },
    onError: (err) =>
      toast.error(
        err instanceof ApiError && err.status === 409
          ? "Role is still assigned to members."
          : "Delete failed.",
      ),
  });

  if (roles.isError) {
    return <p className="text-sm text-muted-foreground">You don't have permission to manage roles.</p>;
  }

  return (
    <div>
      <div className="mb-3 flex justify-end">
        <Button size="sm" onClick={() => setEditing("new")}>
          New role
        </Button>
      </div>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Name</TableHead>
            <TableHead>Rules</TableHead>
            <TableHead className="w-32" />
          </TableRow>
        </TableHeader>
        <TableBody>
          {(roles.data ?? []).map((r) => (
            <TableRow key={r.id}>
              <TableCell className="font-medium">{r.name}</TableCell>
              <TableCell className="text-sm text-muted-foreground">
                {r.rules.map((rule, i) => (
                  <div key={i}>{ruleSummary(rule)}</div>
                ))}
              </TableCell>
              <TableCell className="text-right">
                <Button variant="ghost" size="sm" onClick={() => setEditing(r)}>
                  Edit
                </Button>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => {
                    if (confirm(`Delete role "${r.name}"?`)) remove.mutate(r.id);
                  }}
                >
                  Delete
                </Button>
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      {editing !== null ? (
        <RoleDialog spaceId={spaceId} role={editing === "new" ? null : editing} onClose={() => setEditing(null)} />
      ) : null}
    </div>
  );
}

function RoleDialog({ spaceId, role, onClose }: { spaceId: string; role: Role | null; onClose: () => void }) {
  const queryClient = useQueryClient();
  const types = useContentTypes(spaceId);
  const [name, setName] = useState(role?.name ?? "");
  const [rules, setRules] = useState<Rule[]>(role?.rules ?? [{ actions: ["content.read"] }]);
  const [error, setError] = useState<string | null>(null);

  const save = useMutation({
    mutationFn: () =>
      role === null
        ? api("POST", `/mgmt/v1/spaces/${spaceId}/roles`, { name, rules })
        : api("PUT", `/mgmt/v1/spaces/${spaceId}/roles/${role.id}`, { name, rules }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["roles", spaceId] });
      onClose();
    },
    onError: (err) =>
      setError(
        err instanceof ApiError
          ? `${err.error}${err.details ? ": " + Object.entries(err.details).map(([k, v]) => `${k} ${v}`).join(", ") : ""}`
          : "save failed",
      ),
  });

  function patchRule(i: number, patch: Partial<Rule>) {
    setRules((rs) => rs.map((r, j) => (j === i ? { ...r, ...patch } : r)));
  }

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="max-h-[80vh] overflow-y-auto sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>{role === null ? "Create role" : "Edit role"}</DialogTitle>
        </DialogHeader>
        <div className="grid gap-4">
          <div className="grid gap-2">
            <Label>Name</Label>
            <Input value={name} onChange={(e) => setName(e.target.value)} />
          </div>
          {rules.map((rule, i) => (
            <div key={i} className="grid gap-2 rounded-md border p-3">
              <div className="flex items-center justify-between">
                <Label className="text-xs">Rule {i + 1}</Label>
                <Button
                  variant="ghost"
                  size="icon"
                  className="size-6"
                  onClick={() => setRules((rs) => rs.filter((_, j) => j !== i))}
                >
                  <Trash2 className="size-3.5" />
                </Button>
              </div>
              <div className="grid grid-cols-2 gap-1.5">
                {RBAC_ACTIONS.map((a) => (
                  <label key={a} className="flex items-center gap-1.5 text-sm">
                    <Checkbox
                      checked={rule.actions.includes(a)}
                      onCheckedChange={(c) =>
                        patchRule(i, {
                          actions: c === true ? [...rule.actions, a] : rule.actions.filter((x) => x !== a),
                        })
                      }
                    />
                    {a}
                  </label>
                ))}
              </div>
              <div className="grid gap-1">
                <Label className="text-xs">Path prefix (optional, e.g. blog)</Label>
                <Input
                  value={rule.path_prefix ?? ""}
                  onChange={(e) => patchRule(i, { path_prefix: e.target.value === "" ? undefined : e.target.value })}
                />
              </div>
              <div className="grid gap-1">
                <Label className="text-xs">Content types (optional)</Label>
                <div className="flex flex-wrap gap-2">
                  {(types.data ?? []).map((t) => (
                    <label key={t.slug} className="flex items-center gap-1.5 text-sm">
                      <Checkbox
                        checked={(rule.content_types ?? []).includes(t.slug)}
                        onCheckedChange={(c) => {
                          const cur = rule.content_types ?? [];
                          const next = c === true ? [...cur, t.slug] : cur.filter((x) => x !== t.slug);
                          patchRule(i, { content_types: next.length === 0 ? undefined : next });
                        }}
                      />
                      {t.slug}
                    </label>
                  ))}
                </div>
              </div>
            </div>
          ))}
          <Button
            variant="outline"
            size="sm"
            className="w-fit"
            onClick={() => setRules((rs) => [...rs, { actions: ["content.read"] }])}
          >
            <Plus className="size-4" /> Add rule
          </Button>
          {error !== null ? <p className="text-sm text-destructive">{error}</p> : null}
        </div>
        <DialogFooter>
          <Button onClick={() => save.mutate()} disabled={save.isPending || !name || rules.length === 0}>
            {role === null ? "Create" : "Save"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
