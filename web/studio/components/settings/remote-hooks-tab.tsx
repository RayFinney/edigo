"use client";

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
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
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { api, ApiError } from "@/lib/api";
import { HOOK_POINTS } from "@/lib/catalog";
import { SecretDialog } from "./secret-dialog";

interface RemoteHook {
  id: string;
  hook_point: string;
  url: string;
  timeout_ms: number;
  failure_mode: string;
  position: number;
  disabled?: boolean;
  created_at: string;
}

export function RemoteHooksTab({ spaceId }: { spaceId: string }) {
  const queryClient = useQueryClient();
  const hooks = useQuery({
    queryKey: ["remote-hooks", spaceId],
    queryFn: async () =>
      (await api<{ remote_hooks: RemoteHook[] }>("GET", `/mgmt/v1/spaces/${spaceId}/remote-hooks`)).remote_hooks,
  });

  const [creating, setCreating] = useState(false);
  const [secret, setSecret] = useState<string | null>(null);

  const remove = useMutation({
    mutationFn: (id: string) => api("DELETE", `/mgmt/v1/spaces/${spaceId}/remote-hooks/${id}`),
    onSuccess: () => {
      toast.success("Remote hook deleted");
      void queryClient.invalidateQueries({ queryKey: ["remote-hooks", spaceId] });
    },
    onError: (err) => toast.error(err instanceof ApiError ? err.error : "Delete failed"),
  });

  if (hooks.isError) {
    return <p className="text-sm text-muted-foreground">You don't have permission to manage remote hooks.</p>;
  }

  return (
    <div>
      <p className="mb-3 text-sm text-muted-foreground">
        Remote hooks are called synchronously inside write operations (mutate/veto). Keep them fast; see
        docs/webhooks-and-plugins.md and @edigo/plugin-host.
      </p>
      <div className="mb-3 flex justify-end">
        <Button size="sm" onClick={() => setCreating(true)}>
          New remote hook
        </Button>
      </div>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Hook point</TableHead>
            <TableHead>URL</TableHead>
            <TableHead>Failure mode</TableHead>
            <TableHead>Timeout</TableHead>
            <TableHead className="w-24" />
          </TableRow>
        </TableHeader>
        <TableBody>
          {(hooks.data ?? []).map((h) => (
            <TableRow key={h.id}>
              <TableCell>
                <Badge variant="secondary">{h.hook_point}</Badge>
              </TableCell>
              <TableCell className="max-w-48 truncate text-sm text-muted-foreground">{h.url}</TableCell>
              <TableCell className="text-sm">{h.failure_mode}</TableCell>
              <TableCell className="text-sm text-muted-foreground">{h.timeout_ms} ms</TableCell>
              <TableCell>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => {
                    if (confirm("Delete this remote hook?")) remove.mutate(h.id);
                  }}
                >
                  Delete
                </Button>
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      {creating ? (
        <RemoteHookDialog spaceId={spaceId} onClose={() => setCreating(false)} onSecret={setSecret} />
      ) : null}
      {secret !== null ? (
        <SecretDialog title="Remote-hook signing secret" secret={secret} onClose={() => setSecret(null)} />
      ) : null}
    </div>
  );
}

function RemoteHookDialog({
  spaceId,
  onClose,
  onSecret,
}: {
  spaceId: string;
  onClose: () => void;
  onSecret: (s: string) => void;
}) {
  const queryClient = useQueryClient();
  const [hookPoint, setHookPoint] = useState("story.publish");
  const [url, setUrl] = useState("");
  const [failureMode, setFailureMode] = useState<"open" | "closed">("closed");
  const [timeoutMs, setTimeoutMs] = useState(2000);
  const [error, setError] = useState<string | null>(null);

  const create = useMutation({
    mutationFn: () =>
      api<{ secret: string }>("POST", `/mgmt/v1/spaces/${spaceId}/remote-hooks`, {
        hook_point: hookPoint,
        url,
        failure_mode: failureMode,
        timeout_ms: timeoutMs,
      }),
    onSuccess: (res) => {
      void queryClient.invalidateQueries({ queryKey: ["remote-hooks", spaceId] });
      onClose();
      onSecret(res.secret);
    },
    onError: (err) =>
      setError(
        err instanceof ApiError
          ? `${err.error}${err.details ? ": " + Object.entries(err.details).map(([k, v]) => `${k} ${v}`).join(", ") : ""}`
          : "create failed",
      ),
  });

  let urlErr: string | null = null;
  if (url !== "") {
    try {
      const u = new URL(url);
      if (u.protocol !== "https:" && u.protocol !== "http:") urlErr = "must be http(s)"; // [S16]
    } catch {
      urlErr = "not a valid URL";
    }
  }

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Create remote hook</DialogTitle>
          <DialogDescription>The signing secret is shown once after creation.</DialogDescription>
        </DialogHeader>
        <div className="grid gap-4">
          <div className="grid gap-2">
            <Label>Hook point</Label>
            <Select value={hookPoint} onValueChange={setHookPoint}>
              <SelectTrigger>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {HOOK_POINTS.map((p) => (
                  <SelectItem key={p} value={p}>
                    {p}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          <div className="grid gap-2">
            <Label>URL (https)</Label>
            <Input value={url} onChange={(e) => setUrl(e.target.value)} />
            {urlErr !== null ? <span className="text-xs text-destructive">{urlErr}</span> : null}
          </div>
          <div className="grid gap-2">
            <Label>Failure mode</Label>
            <Select value={failureMode} onValueChange={(v) => setFailureMode(v as "open" | "closed")}>
              <SelectTrigger>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="closed">closed — unreachable hook blocks the operation</SelectItem>
                <SelectItem value="open">open — unreachable hook is skipped</SelectItem>
              </SelectContent>
            </Select>
          </div>
          <div className="grid gap-2">
            <Label>Timeout (ms)</Label>
            <Input
              type="number"
              value={timeoutMs}
              onChange={(e) => setTimeoutMs(Number(e.target.value))}
            />
          </div>
          {error !== null ? <p className="text-sm text-destructive">{error}</p> : null}
        </div>
        <DialogFooter>
          <Button onClick={() => create.mutate()} disabled={create.isPending || !url || urlErr !== null}>
            Create
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
