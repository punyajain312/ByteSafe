import { useEffect, useState, type FormEvent } from "react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { errorMessage } from "@/lib/api";
import type { FileItem } from "@/lib/types";

import { useFileMutations } from "./queries";

export function RenameDialog({ file, onClose }: { file: FileItem | null; onClose: () => void }) {
  const { rename } = useFileMutations();
  const [name, setName] = useState("");

  useEffect(() => {
    if (file) setName(file.filename);
  }, [file]);

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (!file) return;
    const filename = name.trim();
    if (!filename || filename === file.filename) {
      onClose();
      return;
    }
    try {
      await rename.mutateAsync({ id: file.id, filename });
      toast.success("Renamed");
      onClose();
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  return (
    <Dialog open={file !== null} onOpenChange={(open) => !open && onClose()}>
      <DialogContent>
        <form onSubmit={submit} className="grid gap-4">
          <DialogHeader>
            <DialogTitle>Rename file</DialogTitle>
          </DialogHeader>
          <div className="grid gap-2">
            <Label htmlFor="rename-input">Name</Label>
            <Input id="rename-input" value={name} onChange={(e) => setName(e.target.value)} maxLength={255} autoFocus required />
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>
              Cancel
            </Button>
            <Button type="submit" disabled={rename.isPending}>
              {rename.isPending ? "Renaming…" : "Rename"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
