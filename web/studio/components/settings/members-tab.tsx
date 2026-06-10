"use client";

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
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
import { useAuth } from "@/lib/auth";
import { useRoles, type Role } from "./roles-tab";

interface Member {
  id: string;
  user_id: string;
  role_id: string;
  created_at: string;
}

interface DirectoryUser {
  id: string;
  email: string;
  name: string;
}

export function MembersTab({ spaceId }: { spaceId: string }) {
  const { user } = useAuth();
  const queryClient = useQueryClient();
  const roles = useRoles(spaceId);
  const members = useQuery({
    queryKey: ["members", spaceId],
    queryFn: async () => (await api<{ members: Member[] }>("GET", `/mgmt/v1/spaces/${spaceId}/members`)).members,
  });
  // User directory is admin-only server-side; fetched only for admins, and a
  // 403 simply degrades to the UUID input [S22].
  const directory = useQuery({
    queryKey: ["users"],
    queryFn: async () => (await api<{ users: DirectoryUser[] }>("GET", "/mgmt/v1/users?per_page=100")).users,
    enabled: user?.is_admin === true,
  });

  const remove = useMutation({
    mutationFn: (memberId: string) => api("DELETE", `/mgmt/v1/spaces/${spaceId}/members/${memberId}`),
    onSuccess: () => {
      toast.success("Member removed");
      void queryClient.invalidateQueries({ queryKey: ["members", spaceId] });
    },
    onError: (err) => toast.error(err instanceof ApiError ? err.error : "Remove failed"),
  });

  if (members.isError) {
    return <p className="text-sm text-muted-foreground">You don't have permission to manage members.</p>;
  }

  const userById = new Map((directory.data ?? []).map((u) => [u.id, u]));
  const roleById = new Map((roles.data ?? []).map((r) => [r.id, r]));

  return (
    <div>
      <div className="mb-3 flex justify-end">
        <AddMemberDialog
          spaceId={spaceId}
          roles={roles.data ?? []}
          directory={directory.data}
          onAdded={() => void queryClient.invalidateQueries({ queryKey: ["members", spaceId] })}
        />
      </div>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>User</TableHead>
            <TableHead>Role</TableHead>
            <TableHead>Since</TableHead>
            <TableHead className="w-24" />
          </TableRow>
        </TableHeader>
        <TableBody>
          {(members.data ?? []).map((m) => {
            const u = userById.get(m.user_id);
            return (
              <TableRow key={m.id}>
                <TableCell>
                  {u !== undefined ? (
                    <span>
                      {u.name} <span className="text-muted-foreground">({u.email})</span>
                    </span>
                  ) : (
                    <code className="text-xs">{m.user_id}</code>
                  )}
                </TableCell>
                <TableCell>{roleById.get(m.role_id)?.name ?? m.role_id}</TableCell>
                <TableCell className="text-sm text-muted-foreground">
                  {new Date(m.created_at).toLocaleDateString()}
                </TableCell>
                <TableCell>
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() => {
                      if (confirm("Remove this member from the space?")) remove.mutate(m.id);
                    }}
                  >
                    Remove
                  </Button>
                </TableCell>
              </TableRow>
            );
          })}
        </TableBody>
      </Table>
    </div>
  );
}

function AddMemberDialog({
  spaceId,
  roles,
  directory,
  onAdded,
}: {
  spaceId: string;
  roles: Role[];
  directory: DirectoryUser[] | undefined;
  onAdded: () => void;
}) {
  const [open, setOpen] = useState(false);
  const [userId, setUserId] = useState("");
  const [roleId, setRoleId] = useState("");
  const [error, setError] = useState<string | null>(null);

  const add = useMutation({
    mutationFn: () => api("POST", `/mgmt/v1/spaces/${spaceId}/members`, { user_id: userId, role_id: roleId }),
    onSuccess: () => {
      onAdded();
      setOpen(false);
      setUserId("");
    },
    onError: (err) =>
      setError(
        err instanceof ApiError
          ? `${err.error}${err.details ? ": " + Object.entries(err.details).map(([k, v]) => `${k} ${v}`).join(", ") : ""}`
          : "add failed",
      ),
  });

  return (
    <Dialog open={open} onOpenChange={(o) => { setOpen(o); setError(null); }}>
      <DialogTrigger asChild>
        <Button size="sm">Add member</Button>
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Add member</DialogTitle>
          <DialogDescription>
            {directory !== undefined
              ? "Pick a user from the directory and assign a role."
              : "Enter the user's ID (admins can browse the directory; ask one if you don't know the ID)."}
          </DialogDescription>
        </DialogHeader>
        <div className="grid gap-4">
          <div className="grid gap-2">
            <Label>User</Label>
            {directory !== undefined ? (
              <Select value={userId} onValueChange={setUserId}>
                <SelectTrigger>
                  <SelectValue placeholder="pick a user" />
                </SelectTrigger>
                <SelectContent>
                  {directory.map((u) => (
                    <SelectItem key={u.id} value={u.id}>
                      {u.name} ({u.email})
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            ) : (
              <Input value={userId} onChange={(e) => setUserId(e.target.value)} placeholder="user uuid" />
            )}
          </div>
          <div className="grid gap-2">
            <Label>Role</Label>
            <Select value={roleId} onValueChange={setRoleId}>
              <SelectTrigger>
                <SelectValue placeholder="pick a role" />
              </SelectTrigger>
              <SelectContent>
                {roles.map((r) => (
                  <SelectItem key={r.id} value={r.id}>
                    {r.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          {error !== null ? <p className="text-sm text-destructive">{error}</p> : null}
        </div>
        <DialogFooter>
          <Button onClick={() => add.mutate()} disabled={add.isPending || !userId || !roleId}>
            Add
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
