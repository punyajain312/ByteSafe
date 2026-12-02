import { useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { toast } from "sonner";

import { useAuth, useUser } from "@/auth/context";
import { StorageLedger } from "@/components/StorageLedger";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import { PageHeader } from "@/components/PageHeader";
import { useStorageStats } from "@/features/files/queries";
import { api, errorMessage } from "@/lib/api";
import { formatBytes } from "@/lib/format";
import { useIsDemo } from "@/lib/meta";
import type { Session, User } from "@/lib/types";

function ProfileCard() {
  const user = useUser();
  const { setUser } = useAuth();
  const [name, setName] = useState(user.name);
  const [busy, setBusy] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    try {
      setUser(await api<User>("/me", { method: "PATCH", body: { name } }));
      toast.success("Name saved");
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>Profile</CardTitle>
        <CardDescription>Your name is shown to people you share files with.</CardDescription>
      </CardHeader>
      <CardContent>
        <form onSubmit={submit} className="grid max-w-md gap-4">
          <div className="grid gap-2">
            <Label htmlFor="settings-name">Name</Label>
            <Input id="settings-name" value={name} onChange={(e) => setName(e.target.value)} maxLength={100} required />
          </div>
          <div className="grid gap-2">
            <Label htmlFor="settings-email">Email</Label>
            <Input id="settings-email" value={user.email} readOnly disabled aria-describedby="email-hint" />
            <p id="email-hint" className="text-xs text-muted-foreground">
              Your email is how people share files with you. It can't be changed.
            </p>
          </div>
          <div>
            <Button type="submit" disabled={busy || name.trim() === user.name || !name.trim()}>
              {busy ? "Saving…" : "Save name"}
            </Button>
          </div>
        </form>
      </CardContent>
    </Card>
  );
}

function PasswordCard() {
  const { replaceSession } = useAuth();
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const session = await api<Session>("/me/password", {
        method: "POST",
        body: { current_password: current, new_password: next },
      });
      replaceSession(session);
      setCurrent("");
      setNext("");
      toast.success("Password changed. Other devices have been signed out.");
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>Password</CardTitle>
        <CardDescription>Changing it signs you out on every other device.</CardDescription>
      </CardHeader>
      <CardContent>
        <form onSubmit={submit} className="grid max-w-md gap-4">
          {error && (
            <p role="alert" className="rounded-md bg-destructive/10 px-3 py-2 text-sm text-destructive">
              {error}
            </p>
          )}
          <div className="grid gap-2">
            <Label htmlFor="current-password">Current password</Label>
            <Input id="current-password" type="password" autoComplete="current-password" value={current} onChange={(e) => setCurrent(e.target.value)} required />
          </div>
          <div className="grid gap-2">
            <Label htmlFor="new-password">New password</Label>
            <Input id="new-password" type="password" autoComplete="new-password" value={next} onChange={(e) => setNext(e.target.value)} minLength={8} maxLength={72} aria-describedby="new-password-hint" required />
            <p id="new-password-hint" className="text-xs text-muted-foreground">
              At least 8 characters.
            </p>
          </div>
          <div>
            <Button type="submit" disabled={busy}>
              {busy ? "Changing…" : "Change password"}
            </Button>
          </div>
        </form>
      </CardContent>
    </Card>
  );
}

function StorageCard() {
  const stats = useStorageStats();
  const queryClient = useQueryClient();
  return (
    <Card>
      <CardHeader>
        <CardTitle>Storage</CardTitle>
        <CardDescription>
          {stats.data
            ? `${stats.data.file_count} ${stats.data.file_count === 1 ? "file" : "files"}, ${formatBytes(stats.data.logical_bytes)} in total.`
            : "How much space your files use."}
        </CardDescription>
      </CardHeader>
      <CardContent>
        {stats.isPending ? (
          <Skeleton className="h-14" />
        ) : stats.isError ? (
          <p className="text-sm text-muted-foreground">
            Couldn't load storage.{" "}
            <button type="button" className="text-primary underline-offset-4 hover:underline" onClick={() => queryClient.invalidateQueries({ queryKey: ["me", "stats"] })}>
              Try again
            </button>
          </p>
        ) : (
          <StorageLedger logicalBytes={stats.data.logical_bytes} physicalBytes={stats.data.physical_bytes} />
        )}
      </CardContent>
    </Card>
  );
}

export function SettingsPage() {
  const readOnly = useIsDemo(useUser().email);
  return (
    <>
      <PageHeader title="Settings" />
      <div className="grid gap-4">
        <StorageCard />
        {readOnly ? (
          <Card>
            <CardHeader>
              <CardTitle>Profile and password</CardTitle>
              <CardDescription>
                These can't be changed on the demo account, because everyone who tries the demo shares it. Create your
                own account to set a name and password.
              </CardDescription>
            </CardHeader>
          </Card>
        ) : (
          <>
            <ProfileCard />
            <PasswordCard />
          </>
        )}
      </div>
    </>
  );
}
