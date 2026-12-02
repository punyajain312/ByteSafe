import { useQuery } from "@tanstack/react-query";
import { DownloadIcon } from "lucide-react";
import { Link, useParams } from "react-router-dom";

import { FileGlyph } from "@/components/FileGlyph";
import { Logo } from "@/components/Logo";
import { ThemeToggle } from "@/components/ThemeToggle";
import { buttonVariants } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { api, ApiError, errorMessage, publicDownloadUrl, publicThumbnailUrl } from "@/lib/api";
import { formatBytes, formatWhen, hasThumbnail } from "@/lib/format";
import type { PublicFile } from "@/lib/types";

/** The page a public link opens. No sign-in needed. */
export function SharedLinkPage() {
  const { shareId = "" } = useParams();
  const file = useQuery({
    queryKey: ["public", "file", shareId],
    queryFn: () => api<PublicFile>(`/public/files/${shareId}`, { auth: false }),
    retry: false,
  });
  const gone = file.error instanceof ApiError && file.error.status === 404;

  return (
    <div className="flex min-h-svh flex-col">
      <header className="flex items-center justify-between px-4 py-3 sm:px-6">
        <Link to="/" className="rounded-md focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none">
          <Logo />
        </Link>
        <ThemeToggle />
      </header>
      <main className="grid flex-1 place-items-center px-4 pb-16">
        <div className="w-full max-w-md overflow-hidden rounded-2xl border bg-card p-6 shadow-lift">
          {file.isPending ? (
            <div className="space-y-3" role="status" aria-label="Loading file">
              <Skeleton className="h-10 w-10" />
              <Skeleton className="h-6 w-3/4" />
              <Skeleton className="h-9" />
            </div>
          ) : file.isError ? (
            <>
              <h1 className="text-xl font-semibold tracking-tight">{gone ? "This link no longer works" : "Couldn't open this link"}</h1>
              <p className="mt-2 text-sm text-muted-foreground">
                {gone
                  ? "The owner turned off sharing or deleted the file. Ask them for a new link."
                  : errorMessage(file.error)}
              </p>
              <Link to="/" className={buttonVariants({ variant: "outline", className: "mt-5" })}>
                Go to ByteSafe
              </Link>
            </>
          ) : (
            <>
              {hasThumbnail(file.data.mime_type) ? (
                <img src={publicThumbnailUrl(file.data.share_id)} alt="" className="-mx-6 -mt-6 mb-5 block max-h-64 w-[calc(100%+3rem)] max-w-none bg-muted object-cover" />
              ) : (
                <FileGlyph mime={file.data.mime_type} className="size-12 rounded-xl [&_svg]:size-6" />
              )}
              <h1 className="mt-4 text-xl font-semibold tracking-tight break-words">{file.data.filename}</h1>
              <p className="tabular mt-1 text-sm text-muted-foreground">
                {formatBytes(file.data.size)} · shared by {file.data.owner_name} {formatWhen(file.data.shared_at)}
              </p>
              {/* A plain link: the browser streams the file straight to disk. */}
              <a href={publicDownloadUrl(file.data.share_id)} download={file.data.filename} className={buttonVariants({ size: "lg", className: "mt-6 w-full" })}>
                <DownloadIcon />
                Download
              </a>
              <p className="mt-3 text-xs text-muted-foreground">
                Only open files from people you trust. ByteSafe does not scan uploads.
              </p>
            </>
          )}
        </div>
      </main>
    </div>
  );
}
