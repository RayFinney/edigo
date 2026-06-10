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
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { api, ApiError } from "@/lib/api";
import { EVENT_TYPES } from "@/lib/catalog";
import { SecretDialog } from "./secret-dialog";

interface Webhook {
  id: string;
  name: string;
  url: string;
  event_types: string[];
  disabled: boolean;
  created_at: string;
}

interface Delivery {
  id: string;
  event_type: string;
  status: string;
  attempts: number;
  next_attempt_at: string;
  created_at: string;
  last_error?: string;
}

// http(s)-only client-side check for UX; the server validates authoritatively [S16].
function urlError(raw: string): string | null {
  if (raw === "") return "required";
  try {
    const u = new URL(raw);
    if (u.protocol !== "https:" && u.protocol !== "http:") return "must be http(s)";
    return null;
  } catch {
    return "not a valid URL";
  }
}

export function WebhooksTab({ spaceId }: { spaceId: string }) {
  const queryClient = useQueryClient();
  const webhooks = useQuery({
    queryKey: ["webhooks", spaceId],
    queryFn: async () => (await api<{ webhooks: Webhook[] }>("GET", `/mgmt/v1/spaces/${spaceId}/webhooks`)).webhooks,
  });

  const [editing, setEditing] = useState<Webhook | "new" | null>(null);
  const [secret, setSecret] = useState<string | null>(null);
  const [deliveriesFor, setDeliveriesFor] = useState<Webhook | null>(null);

  const remove = useMutation({
    mutationFn: (id: string) => api("DELETE", `/mgmt/v1/spaces/${spaceId}/webhooks/${id}`),
    onSuccess: () => {
      toast.success("Webhook deleted");
      void queryClient.invalidateQueries({ queryKey: ["webhooks", spaceId] });
    },
    onError: (err) => toast.error(err instanceof ApiError ? err.error : "Delete failed"),
  });

  if (webhooks.isError) {
    return <p className="text-sm text-muted-foreground">You don't have permission to manage webhooks.</p>;
  }

  return (
    <div>
      <div className="mb-3 flex justify-end">
        <Button size="sm" onClick={() => setEditing("new")}>
          New webhook
        </Button>
      </div>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Name</TableHead>
            <TableHead>URL</TableHead>
            <TableHead>Events</TableHead>
            <TableHead>Status</TableHead>
            <TableHead className="w-56" />
          </TableRow>
        </TableHeader>
        <TableBody>
          {(webhooks.data ?? []).map((w) => (
            <TableRow key={w.id}>
              <TableCell className="font-medium">{w.name}</TableCell>
              <TableCell className="max-w-48 truncate text-sm text-muted-foreground">{w.url}</TableCell>
              <TableCell className="text-sm text-muted-foreground">{w.event_types.length}</TableCell>
              <TableCell>
                <Badge variant={w.disabled ? "outline" : "secondary"}>{w.disabled ? "disabled" : "active"}</Badge>
              </TableCell>
              <TableCell className="text-right">
                <Button variant="ghost" size="sm" onClick={() => setDeliveriesFor(w)}>
                  Deliveries
                </Button>
                <Button variant="ghost" size="sm" onClick={() => setEditing(w)}>
                  Edit
                </Button>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => {
                    if (confirm(`Delete webhook "${w.name}"?`)) remove.mutate(w.id);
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
        <WebhookDialog
          spaceId={spaceId}
          webhook={editing === "new" ? null : editing}
          onClose={() => setEditing(null)}
          onSecret={setSecret}
        />
      ) : null}
      {secret !== null ? (
        <SecretDialog title="Webhook signing secret" secret={secret} onClose={() => setSecret(null)} />
      ) : null}
      {deliveriesFor !== null ? (
        <DeliveriesDialog spaceId={spaceId} webhook={deliveriesFor} onClose={() => setDeliveriesFor(null)} />
      ) : null}
    </div>
  );
}

function WebhookDialog({
  spaceId,
  webhook,
  onClose,
  onSecret,
}: {
  spaceId: string;
  webhook: Webhook | null;
  onClose: () => void;
  onSecret: (s: string) => void;
}) {
  const queryClient = useQueryClient();
  const [name, setName] = useState(webhook?.name ?? "");
  const [url, setUrl] = useState(webhook?.url ?? "");
  const [eventTypes, setEventTypes] = useState<string[]>(webhook?.event_types ?? []);
  const [rotate, setRotate] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const save = useMutation({
    mutationFn: () =>
      webhook === null
        ? api<{ secret: string }>("POST", `/mgmt/v1/spaces/${spaceId}/webhooks`, { name, url, event_types: eventTypes })
        : api<{ secret?: string }>("PUT", `/mgmt/v1/spaces/${spaceId}/webhooks/${webhook.id}`, {
            name,
            url,
            event_types: eventTypes,
            disabled: webhook.disabled,
            rotate_secret: rotate,
          }),
    onSuccess: (res) => {
      void queryClient.invalidateQueries({ queryKey: ["webhooks", spaceId] });
      onClose();
      if (typeof res?.secret === "string") onSecret(res.secret);
    },
    onError: (err) =>
      setError(
        err instanceof ApiError
          ? `${err.error}${err.details ? ": " + Object.entries(err.details).map(([k, v]) => `${k} ${v}`).join(", ") : ""}`
          : "save failed",
      ),
  });

  const urlErr = url !== "" ? urlError(url) : null;

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="max-h-[80vh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>{webhook === null ? "Create webhook" : "Edit webhook"}</DialogTitle>
        </DialogHeader>
        <div className="grid gap-4">
          <div className="grid gap-2">
            <Label>Name</Label>
            <Input value={name} onChange={(e) => setName(e.target.value)} />
          </div>
          <div className="grid gap-2">
            <Label>URL (https)</Label>
            <Input value={url} onChange={(e) => setUrl(e.target.value)} placeholder="https://example.com/hooks/edigo" />
            {urlErr !== null ? <span className="text-xs text-destructive">{urlErr}</span> : null}
          </div>
          <div className="grid gap-1">
            <Label>Event types</Label>
            <div className="grid grid-cols-2 gap-1.5">
              {EVENT_TYPES.map((et) => (
                <label key={et} className="flex items-center gap-1.5 text-sm">
                  <Checkbox
                    checked={eventTypes.includes(et)}
                    onCheckedChange={(c) =>
                      setEventTypes(c === true ? [...eventTypes, et] : eventTypes.filter((x) => x !== et))
                    }
                  />
                  {et}
                </label>
              ))}
            </div>
          </div>
          {webhook !== null ? (
            <label className="flex items-center gap-2 text-sm">
              <Checkbox checked={rotate} onCheckedChange={(c) => setRotate(c === true)} />
              rotate signing secret (new value shown once)
            </label>
          ) : null}
          {error !== null ? <p className="text-sm text-destructive">{error}</p> : null}
        </div>
        <DialogFooter>
          <Button
            onClick={() => save.mutate()}
            disabled={save.isPending || !name || urlError(url) !== null || eventTypes.length === 0}
          >
            {webhook === null ? "Create" : "Save"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function DeliveriesDialog({
  spaceId,
  webhook,
  onClose,
}: {
  spaceId: string;
  webhook: Webhook;
  onClose: () => void;
}) {
  const deliveries = useQuery({
    queryKey: ["deliveries", spaceId, webhook.id],
    queryFn: async () =>
      (
        await api<{ deliveries: Delivery[] }>(
          "GET",
          `/mgmt/v1/spaces/${spaceId}/webhooks/${webhook.id}/deliveries?per_page=25`,
        )
      ).deliveries,
  });

  const redeliver = useMutation({
    mutationFn: (deliveryId: string) =>
      api("POST", `/mgmt/v1/spaces/${spaceId}/webhooks/${webhook.id}/deliveries/${deliveryId}/redeliver`),
    onSuccess: () => {
      toast.success("Redelivery queued");
      void deliveries.refetch();
    },
    onError: (err) => toast.error(err instanceof ApiError ? err.error : "Redeliver failed"),
  });

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="max-h-[80vh] overflow-y-auto sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>Deliveries — {webhook.name}</DialogTitle>
        </DialogHeader>
        {deliveries.isPending ? <p className="text-sm text-muted-foreground">Loading…</p> : null}
        <div className="grid gap-2">
          {(deliveries.data ?? []).map((d) => (
            <div key={d.id} className="flex items-center gap-2 rounded-md border px-3 py-2 text-sm">
              <Badge
                variant={d.status === "delivered" ? "secondary" : d.status === "dead" ? "destructive" : "outline"}
              >
                {d.status}
              </Badge>
              <span className="font-mono text-xs">{d.event_type}</span>
              <span className="text-xs text-muted-foreground">
                {d.attempts} attempt{d.attempts === 1 ? "" : "s"} · {new Date(d.created_at).toLocaleString()}
              </span>
              {typeof d.last_error === "string" && d.last_error !== "" ? (
                <span className="truncate text-xs text-destructive">{d.last_error}</span>
              ) : null}
              <Button
                variant="outline"
                size="sm"
                className="ml-auto"
                disabled={redeliver.isPending}
                onClick={() => redeliver.mutate(d.id)}
              >
                Redeliver
              </Button>
            </div>
          ))}
          {deliveries.data !== undefined && deliveries.data.length === 0 ? (
            <p className="text-sm text-muted-foreground">No deliveries yet.</p>
          ) : null}
        </div>
      </DialogContent>
    </Dialog>
  );
}
