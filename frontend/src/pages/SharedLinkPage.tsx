import { useQuery } from "@tanstack/react-query";
import { DownloadIcon } from "lucide-react";
import { Link, useParams } from "react-router-dom";

import { FileGlyph } from "@/components/FileGlyph";
import { Logo } from "@/components/Logo";
import { ThemeToggle } from "@/components/ThemeToggle";
import { buttonVariants } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { api, ApiError, errorMessage, publicDownloadUrl } from "@/lib/api";
import { formatBytes, formatWhen } from "@/lib/format";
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
        <div className="w-full max-w-md rounded-xl border bg-card p-6 shadow-sm">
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
              <FileGlyph mime={file.data.mime_type} className="size-10 [&_svg]:size-5" />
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
