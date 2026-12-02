import { CopyIcon, GlobeIcon, LockIcon, XIcon } from "lucide-react";
import { useState, type FormEvent } from "react";
import { toast } from "sonner";

import { Avatar, AvatarFallback } from "@/components/ui/avatar";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import { errorMessage } from "@/lib/api";
import { copyText } from "@/lib/clipboard";
import { formatWhen, initials } from "@/lib/format";
import type { FileItem } from "@/lib/types";

import { shareUrl, useFileMutations, useRecipients } from "./queries";

/**
 * Everything about who can open one file: specific people, and the public link.
 * `file` comes from the list query, so it updates as soon as a change is saved.
 */
export function ShareDialog({ file, onClose }: { file: FileItem | null; onClose: () => void }) {
  const { publish, unpublish, share, unshare } = useFileMutations();
  const recipients = useRecipients(file?.id ?? null);
  const [email, setEmail] = useState("");

  async function addPerson(e: FormEvent) {
    e.preventDefault();
    if (!file || !email.trim()) return;
    try {
      await share.mutateAsync({ id: file.id, email: email.trim() });
      toast.success(`Shared with ${email.trim()}`);
      setEmail("");
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  async function togglePublic() {
    if (!file) return;
    try {
      if (file.share_id) {
        await unpublish.mutateAsync(file.id);
        toast.success("Public link turned off");
      } else {
        const res = await publish.mutateAsync(file.id);
        await copyText(shareUrl(res.share_id), "Public link created and copied");
      }
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  const link = file?.share_id ? shareUrl(file.share_id) : null;
  const people = recipients.data?.items ?? [];

  return (
    <Dialog open={file !== null} onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle className="truncate pr-6">Share “{file?.filename}”</DialogTitle>
          <DialogDescription>
            People you add get their own copy in “Shared with me”. It takes no extra storage.
          </DialogDescription>
        </DialogHeader>

        <form onSubmit={addPerson} className="grid gap-2">
          <Label htmlFor="share-email">Add a person by email</Label>
          <div className="flex gap-2">
            <Input
              id="share-email"
              type="email"
              placeholder="name@example.com"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              autoComplete="off"
              required
            />
            <Button type="submit" disabled={share.isPending}>
              {share.isPending ? "Sharing…" : "Share"}
            </Button>
          </div>
        </form>

        <div>
          <h3 className="mb-2 text-sm font-medium">People with access</h3>
          {recipients.isPending ? (
            <Skeleton className="h-10" />
          ) : people.length === 0 ? (
            <p className="text-sm text-muted-foreground">Only you. Add someone above to share it.</p>
          ) : (
            <ul className="divide-y rounded-md border">
              {people.map((person) => (
                <li key={person.email} className="flex items-center gap-3 px-3 py-2">
                  <Avatar className="size-7">
                    <AvatarFallback className="text-[0.65rem]">{initials(person.name || person.email)}</AvatarFallback>
                  </Avatar>
                  <div className="min-w-0 flex-1 leading-tight">
                    <p className="truncate text-sm">{person.name || person.email}</p>
                    <p className="truncate text-xs text-muted-foreground">
                      {person.email} · added {formatWhen(person.shared_at)}
                    </p>
                  </div>
                  <Button
                    variant="ghost"
                    size="sm"
                    disabled={unshare.isPending}
                    onClick={() =>
                      file &&
                      unshare
                        .mutateAsync({ id: file.id, email: person.email })
                        .then(() => toast.success(`Removed ${person.email}`))
                        .catch((err) => toast.error(errorMessage(err)))
                    }
                  >
                    <XIcon />
                    Remove
                  </Button>
                </li>
              ))}
            </ul>
          )}
        </div>

        <div className={link ? "rounded-md border border-exposed/40 bg-exposed-soft/60 p-3" : "rounded-md border p-3"}>
          <div className="flex items-start gap-3">
            {link ? (
              <GlobeIcon className="mt-0.5 size-4 text-exposed" aria-hidden="true" />
            ) : (
              <LockIcon className="mt-0.5 size-4 text-muted-foreground" aria-hidden="true" />
            )}
            <div className="min-w-0 flex-1">
              <h3 className="text-sm font-medium">{link ? "Public link is on" : "Public link is off"}</h3>
              <p className="text-sm text-muted-foreground">
                {link
                  ? `Anyone with this link can download the file, without signing in. Downloaded ${file?.download_count ?? 0} times.`
                  : "Turn it on to let anyone with the link download this file."}
              </p>
            </div>
            <Button
              variant={link ? "outline" : "secondary"}
              size="sm"
              disabled={publish.isPending || unpublish.isPending}
              onClick={togglePublic}
            >
              {link ? "Turn off link" : "Create public link"}
            </Button>
          </div>
          {link && (
            <div className="mt-3 flex gap-2">
              <Input readOnly value={link} aria-label="Public link" onFocus={(e) => e.currentTarget.select()} className="bg-background" />
              <Button variant="outline" onClick={() => copyText(link, "Link copied")}>
                <CopyIcon />
                Copy link
              </Button>
            </div>
          )}
        </div>
      </DialogContent>
    </Dialog>
  );
}
