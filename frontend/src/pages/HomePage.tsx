import { useQuery } from "@tanstack/react-query";
import { ArrowRightIcon, FilesIcon, GlobeIcon, HardDriveIcon, UsersIcon } from "lucide-react";
import { Link } from "react-router-dom";

import { useUser } from "@/auth/context";
import { FileThumb } from "@/components/FileThumb";
import { StatTile } from "@/components/StatTile";
import { StorageLedger } from "@/components/StorageLedger";
import { buttonVariants } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { VisibilityBadge } from "@/components/VisibilityBadge";
import { useStorageStats } from "@/features/files/queries";
import { api } from "@/lib/api";
import { formatBytes, formatWhen, percent } from "@/lib/format";
import type { FileItem, Page } from "@/lib/types";

function greeting(): string {
  const hour = new Date().getHours();
  if (hour < 12) return "Good morning";
  if (hour < 18) return "Good afternoon";
  return "Good evening";
}

/** The first page after signing in: where things stand, and the newest files. */
export function HomePage() {
  const user = useUser();
  const stats = useStorageStats();
  const recent = useQuery({
    queryKey: ["files", "recent"],
    queryFn: () => api<Page<FileItem>>("/files?sort=date&order=desc&page_size=8"),
  });

  const s = stats.data;
  const savedPct = s ? percent(s.saved_bytes, s.logical_bytes) : 0;
  const items = recent.data?.items ?? [];

  return (
    <>
      <div className="mb-6">
        <h1 className="text-3xl font-semibold tracking-tight">
          {greeting()}, {user.name.split(" ")[0]}
        </h1>
        <p className="mt-1 text-muted-foreground">Here's what's in your vault.</p>
      </div>

      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        {s ? (
          <>
            <StatTile label="Files" value={s.file_count.toLocaleString()} icon={FilesIcon} note={`${formatBytes(s.logical_bytes)} in total`} />
            <StatTile
              label="Stored on disk"
              value={formatBytes(s.physical_bytes)}
              icon={HardDriveIcon}
              note={s.saved_bytes > 0 ? `${formatBytes(s.saved_bytes)} saved by deduplication` : "No duplicates yet"}
            />
            <StatTile label="Public links" value={s.public_count.toLocaleString()} icon={GlobeIcon} tone="exposed" note="Open to anyone with the link" />
            <StatTile label="Shared with you" value={s.shared_with_me_count.toLocaleString()} icon={UsersIcon} note="Files from other people" />
          </>
        ) : (
          Array.from({ length: 4 }, (_, i) => <Skeleton key={i} className="h-28 rounded-xl" />)
        )}
      </div>

      <section className="mt-3 overflow-hidden rounded-xl bg-ink text-ink-foreground" aria-labelledby="storage-heading">
        <div className="relative p-6">
          <div className="hatch-texture pointer-events-none absolute inset-0" aria-hidden="true" />
          <div className="relative grid items-end gap-6 md:grid-cols-[auto_1fr]">
            <div>
              <h2 id="storage-heading" className="text-sm text-ink-foreground/70">
                Space saved by storing identical files once
              </h2>
              <p className="tabular mt-1 text-6xl leading-none font-semibold tracking-tight">{s ? `${savedPct}%` : "–"}</p>
            </div>
            {s && (
              <div className="dark min-w-0">
                <StorageLedger logicalBytes={s.logical_bytes} physicalBytes={s.physical_bytes} className="[&_dt]:text-ink-foreground/70" />
              </div>
            )}
          </div>
        </div>
      </section>

      <section className="mt-8" aria-labelledby="recent-heading">
        <div className="mb-3 flex items-end justify-between gap-4">
          <h2 id="recent-heading" className="text-lg font-semibold tracking-tight">
            Recently added
          </h2>
          <Link to="/files" className={buttonVariants({ variant: "ghost", size: "sm" })}>
            All files
            <ArrowRightIcon />
          </Link>
        </div>

        {recent.isPending ? (
          <div className="grid grid-cols-2 gap-3 md:grid-cols-4">
            {Array.from({ length: 4 }, (_, i) => (
              <Skeleton key={i} className="aspect-[4/3.6] rounded-xl" />
            ))}
          </div>
        ) : items.length === 0 ? (
          <div className="rounded-xl border border-dashed px-6 py-12 text-center">
            <p className="font-medium">Your vault is empty</p>
            <p className="mt-1 text-sm text-muted-foreground">Upload your first files to see them here.</p>
            <Link to="/files" className={buttonVariants({ className: "mt-4" })}>
              Go to my files
            </Link>
          </div>
        ) : (
          <ul className="grid grid-cols-2 gap-3 md:grid-cols-4">
            {items.map((file) => (
              <li key={file.id} className="relative overflow-hidden rounded-xl border bg-card transition-shadow hover:shadow-lift">
                <Link
                  to={`${file.visibility === "shared" ? "/shared" : "/files"}?q=${encodeURIComponent(file.filename)}`}
                  className="block focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none focus-visible:ring-inset"
                >
                  <FileThumb fileId={file.id} mime={file.mime_type} variant="tile" />
                  <div className="border-t px-3 py-2.5">
                    <p className="truncate text-sm font-medium">{file.filename}</p>
                    <p className="tabular truncate text-xs text-muted-foreground">
                      {formatBytes(file.size)} · {formatWhen(file.created_at)}
                    </p>
                  </div>
                </Link>
                {file.visibility !== "private" && <VisibilityBadge visibility={file.visibility} className="absolute top-2 right-2 shadow-sm" />}
              </li>
            ))}
          </ul>
        )}
      </section>
    </>
  );
}
