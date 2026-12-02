import { useQuery } from "@tanstack/react-query";
import { ArrowRightIcon, ChevronRightIcon, FilesIcon, GlobeIcon, UsersIcon } from "lucide-react";
import { Link } from "react-router-dom";

import { useUser } from "@/auth/context";
import { FileThumb } from "@/components/FileThumb";
import { StorageLedger } from "@/components/StorageLedger";
import { buttonVariants } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { ViewToggle } from "@/components/ViewToggle";
import { VisibilityBadge } from "@/components/VisibilityBadge";
import { useStorageStats } from "@/features/files/queries";
import { api } from "@/lib/api";
import { formatBytes, formatWhen, percent } from "@/lib/format";
import type { FileItem, Page } from "@/lib/types";
import { useViewMode } from "@/lib/viewMode";

/** Opens the file's own list, filtered to it. */
function fileLink(file: FileItem): string {
  return `${file.visibility === "shared" ? "/shared" : "/files"}?q=${encodeURIComponent(file.filename)}`;
}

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
  const [view] = useViewMode();
  const items = recent.data?.items ?? [];

  return (
    <>
      <div className="mb-6">
        <h1 className="text-3xl font-semibold tracking-tight">
          {greeting()}, {user.name.split(" ")[0]}
        </h1>
        <p className="mt-1 text-muted-foreground">Here's what's in your vault.</p>
      </div>

      {/* One summary: the headline figure on the left, the counts beside it. */}
      {s ? (
        <section className="grid overflow-hidden rounded-xl border lg:grid-cols-[1.5fr_1fr]" aria-labelledby="storage-heading">
          <div className="relative bg-ink p-6 text-ink-foreground">
            <div className="hatch-texture pointer-events-none absolute inset-0" aria-hidden="true" />
            <div className="relative">
              <h2 id="storage-heading" className="text-sm text-ink-foreground/70">
                Space saved by storing identical files once
              </h2>
              <p className="mt-1 text-6xl leading-none font-semibold tracking-tight">{savedPct}%</p>
              <div className="dark mt-6">
                <StorageLedger logicalBytes={s.logical_bytes} physicalBytes={s.physical_bytes} className="[&_dt]:text-ink-foreground/70" />
              </div>
            </div>
          </div>

          <dl className="divide-y bg-card">
            {[
              { icon: FilesIcon, label: "Files", value: s.file_count.toLocaleString(), note: `${formatBytes(s.logical_bytes)} in total`, to: "/files" },
              { icon: GlobeIcon, label: "Public links", value: s.public_count.toLocaleString(), note: "Open to anyone with the link", to: "/files?visibility=public", exposed: true },
              { icon: UsersIcon, label: "Shared with you", value: s.shared_with_me_count.toLocaleString(), note: "Files from other people", to: "/shared" },
            ].map((row) => (
              <Link
                key={row.label}
                to={row.to}
                className="flex items-center gap-3 px-5 py-4 transition-colors hover:bg-muted focus-visible:bg-muted focus-visible:outline-none"
              >
                <row.icon className={row.exposed ? "size-5 text-exposed" : "size-5 text-primary"} aria-hidden="true" />
                <div className="min-w-0 flex-1">
                  <dt className="text-sm font-medium">{row.label}</dt>
                  <p className="truncate text-xs text-muted-foreground">{row.note}</p>
                </div>
                <dd className="text-2xl font-semibold tracking-tight">{row.value}</dd>
                <ChevronRightIcon className="size-4 text-muted-foreground" aria-hidden="true" />
              </Link>
            ))}
          </dl>
        </section>
      ) : (
        <Skeleton className="h-52 rounded-xl" />
      )}

      <section className="mt-8" aria-labelledby="recent-heading">
        <div className="mb-3 flex items-center gap-2">
          <h2 id="recent-heading" className="mr-auto text-lg font-semibold tracking-tight">
            Recently added
          </h2>
          <Link to="/files" className={buttonVariants({ variant: "ghost", size: "sm" })}>
            All files
            <ArrowRightIcon />
          </Link>
          <ViewToggle />
        </div>

        {recent.isPending ? (
          <div className="space-y-px" role="status" aria-label="Loading recent files">
            {Array.from({ length: 5 }, (_, i) => (
              <Skeleton key={i} className="h-12" />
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
        ) : view === "grid" ? (
          <ul className="grid grid-cols-2 gap-3 md:grid-cols-4">
            {items.map((file) => (
              <li key={file.id} className="relative overflow-hidden rounded-xl border bg-card transition-shadow hover:shadow-lift">
                <Link to={fileLink(file)} className="block focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none focus-visible:ring-inset">
                  <FileThumb fileId={file.id} mime={file.mime_type} variant="tile" />
                  <div className="border-t px-3 py-2.5">
                    <p className="truncate text-sm font-medium">{file.filename}</p>
                    <p className="truncate text-xs text-muted-foreground">
                      {formatBytes(file.size)} · {formatWhen(file.created_at)}
                    </p>
                  </div>
                </Link>
                {file.visibility !== "private" && <VisibilityBadge visibility={file.visibility} className="absolute top-2 right-2 shadow-sm" />}
              </li>
            ))}
          </ul>
        ) : (
          // Rows on the page with hairlines between them, like a file manager.
          <ul className="divide-y border-y">
            {items.map((file) => (
              <li key={file.id}>
                <Link
                  to={fileLink(file)}
                  className="flex items-center gap-3 px-2 py-2 transition-colors hover:bg-muted focus-visible:bg-muted focus-visible:outline-none"
                >
                  <FileThumb fileId={file.id} mime={file.mime_type} variant="row" />
                  <span className="min-w-0 flex-1 truncate text-sm font-medium">{file.filename}</span>
                  {file.visibility !== "private" && <VisibilityBadge visibility={file.visibility} className="hidden sm:inline-flex" />}
                  <span className="hidden w-20 shrink-0 text-right text-sm text-muted-foreground sm:block">{formatBytes(file.size)}</span>
                  <span className="w-28 shrink-0 text-right text-sm text-muted-foreground">{formatWhen(file.created_at)}</span>
                </Link>
              </li>
            ))}
          </ul>
        )}
      </section>
    </>
  );
}
