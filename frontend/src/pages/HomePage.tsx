import { useQuery } from "@tanstack/react-query";
import { ArrowRightIcon, UploadIcon } from "lucide-react";
import { Link } from "react-router-dom";

import { useUser } from "@/auth/context";
import { FileThumb } from "@/components/FileThumb";
import { buttonVariants } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { ViewToggle } from "@/components/ViewToggle";
import { VisibilityBadge } from "@/components/VisibilityBadge";
import { useStorageStats } from "@/features/files/queries";
import { api } from "@/lib/api";
import { formatBytes, formatWhen, percent } from "@/lib/format";
import { useIsDemo, useMeta } from "@/lib/meta";
import type { FileItem, Page, StorageStats } from "@/lib/types";
import { cn } from "@/lib/utils";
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

/**
 * Storage at a glance. The headline is how much of the account's allowance is
 * used. The bar splits that into what is really kept on disk (solid) and what
 * identical files would have added if each copy were stored again (hatched).
 */
function Summary({ stats, limit }: { stats: StorageStats; limit: number }) {
  const used = stats.logical_bytes;
  const onDiskPct = limit > 0 ? (stats.physical_bytes / limit) * 100 : 0;
  const savedPct = limit > 0 ? (stats.saved_bytes / limit) * 100 : 0;
  const counts = [
    { label: "Files", value: stats.file_count, to: "/files" },
    { label: "Public links", value: stats.public_count, to: "/files?visibility=public" },
    { label: "Shared with you", value: stats.shared_with_me_count, to: "/shared" },
  ];

  return (
    <section className="grid rounded-xl border bg-card lg:grid-cols-[1.15fr_1fr]" aria-labelledby="storage-heading">
      <div className="p-6">
        <h2 id="storage-heading" className="text-sm font-medium text-muted-foreground">
          Storage
        </h2>
        <p className="mt-1.5 flex flex-wrap items-baseline gap-x-2">
          <span className="text-4xl font-semibold tracking-tight">{formatBytes(used)}</span>
          <span className="text-muted-foreground">of {formatBytes(limit)} used</span>
        </p>

        <div
          role="img"
          aria-label={`${formatBytes(stats.physical_bytes)} on disk, ${formatBytes(stats.saved_bytes)} saved by deduplication, out of ${formatBytes(limit)}`}
          className="mt-5 flex h-2.5 overflow-hidden rounded-full bg-muted"
        >
          {/* A sliver stays visible even when the account is nearly empty. */}
          {used > 0 && <div className="bg-primary" style={{ width: `${Math.max(onDiskPct, 0.8)}%` }} />}
          {stats.saved_bytes > 0 && <div className="hatch-saved" style={{ width: `${Math.max(savedPct, 0.8)}%` }} />}
        </div>

        <ul className="mt-3 flex flex-wrap gap-x-6 gap-y-1 text-sm">
          <li className="flex items-center gap-2">
            <span className="size-2.5 rounded-full bg-primary" aria-hidden="true" />
            <span className="text-muted-foreground">On disk</span>
            <span className="font-medium">{formatBytes(stats.physical_bytes)}</span>
          </li>
          <li className="flex items-center gap-2">
            <span className="hatch-saved size-2.5 rounded-full" aria-hidden="true" />
            <span className="text-muted-foreground">Saved by deduplication</span>
            <span className="font-medium">
              {formatBytes(stats.saved_bytes)}
              {stats.saved_bytes > 0 && <span className="font-normal text-muted-foreground"> ({percent(stats.saved_bytes, used)}%)</span>}
            </span>
          </li>
        </ul>
      </div>

      <dl className="grid grid-cols-3 border-t lg:border-t-0 lg:border-l">
        {counts.map((count, i) => (
          <Link
            key={count.label}
            to={count.to}
            className={cn(
              "group flex flex-col justify-center gap-1 px-4 py-5 transition-colors hover:bg-muted focus-visible:bg-muted focus-visible:outline-none sm:px-5",
              i > 0 && "border-l",
              i === counts.length - 1 && "rounded-br-xl lg:rounded-tr-xl",
            )}
          >
            <dd className="text-4xl font-semibold tracking-tight">{count.value.toLocaleString()}</dd>
            {/* Room for two lines on narrow screens, so the three numbers stay level. */}
            <dt className="flex min-h-10 items-start gap-1 text-sm leading-5 text-muted-foreground lg:min-h-0 lg:items-center lg:whitespace-nowrap">
              {count.label}
              <ArrowRightIcon className="size-3.5 opacity-0 transition-opacity group-hover:opacity-100 group-focus-visible:opacity-100" aria-hidden="true" />
            </dt>
          </Link>
        ))}
      </dl>
    </section>
  );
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
  const [view] = useViewMode();
  const meta = useMeta();
  const readOnly = useIsDemo(user.email);
  const items = recent.data?.items ?? [];

  return (
    <>
      <div className="mb-6 flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-3xl font-semibold tracking-tight">
            {greeting()}, {user.name.split(" ")[0]}
          </h1>
          <p className="mt-1 text-muted-foreground">Here's what's in your vault.</p>
        </div>
        {!readOnly && (
          <Link to="/files?upload=1" className={buttonVariants()}>
            <UploadIcon />
            Upload files
          </Link>
        )}
      </div>

      {s ? <Summary stats={s} limit={meta.max_account_bytes} /> : <Skeleton className="h-40 rounded-xl" />}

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
