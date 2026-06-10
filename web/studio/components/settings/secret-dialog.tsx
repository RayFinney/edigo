"use client";

// One-time secret display [S11]: the value lives only in this dialog's
// state (handed over imperatively, never cached) and is dropped on close.

import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";

export function SecretDialog({
  title,
  secret,
  onClose,
}: {
  title: string;
  secret: string;
  onClose: () => void;
}) {
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription>
            This value is shown exactly once — copy it now; it cannot be retrieved again.
          </DialogDescription>
        </DialogHeader>
        <div className="flex gap-2">
          <Input readOnly value={secret} className="font-mono text-xs" />
          <Button
            variant="outline"
            onClick={() => {
              void navigator.clipboard.writeText(secret);
              toast.success("Copied");
            }}
          >
            Copy
          </Button>
        </div>
        <Button onClick={onClose}>Done — I copied it</Button>
      </DialogContent>
    </Dialog>
  );
}
