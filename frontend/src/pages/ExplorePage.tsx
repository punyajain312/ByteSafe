import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { CompassIcon, DownloadIcon, SearchIcon } from "lucide-react";
import { useEffect, useState } from "react";

import { FileGlyph } from "@/components/FileGlyph";
import { Pagination } from "@/components/Pagination";
import { buttonVariants } from "@/components/ui/button";
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@/components/ui/empty";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { PageHeader } from "@/components/PageHeader";
import { api, errorMessage, publicDownloadUrl, publicThumbnailUrl } from "@/lib/api";
import { formatBytes, formatWhen, hasThumbnail } from "@/lib/format";
import type { Page, PublicFile } from "@/lib/types";
import { cn } from "@/lib/utils";

const PAGE_SIZE = 20;

export function ExplorePage() {
  const [search, setSearch] = useState("");
  const [q, setQ] = useState("");
  const [page, setPage] = useState(1);

  useEffect(() => {
    const timer = setTimeout(() => {
      setQ(search.trim());
      setPage(1);
    }, 250);
    return () => clearTimeout(timer);
  }, [search]);

  const files = useQuery({
    queryKey: ["public", "list", q, page],
    queryFn: ({ signal }) =>
      api<Page<PublicFile>>(`/public/files?${new URLSearchParams({ q, page: String(page), page_size: String(PAGE_SIZE) })}`, {
        auth: false,
        signal,
      }),
    placeholderData: keepPreviousData,
  });
  const items = files.data?.items ?? [];

  return (
    <>
      <PageHeader title="Public files" description="Files that anyone on ByteSafe has made public. No sign-in is needed to download them." />

      <div className="relative mb-3 max-w-xs">
        <SearchIcon className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground" aria-hidden="true" />
        <Input type="search" aria-label="Search public files by name" placeholder="Search by name" value={search} onChange={(e) => setSearch(e.target.value)} className="pl-8" />
      </div>

      <div className={cn("overflow-hidden rounded-lg border bg-card transition-opacity", files.isPlaceholderData && "opacity-60")}>
        {files.isPending ? (
          <div className="space-y-px p-3" role="status" aria-label="Loading public files">
            {Array.from({ length: 5 }, (_, i) => (
              <Skeleton key={i} className="h-11" />
            ))}
          </div>
        ) : files.isError ? (
          <Empty>
            <EmptyHeader>
              <EmptyTitle>Couldn't load public files</EmptyTitle>
              <EmptyDescription>{errorMessage(files.error)}</EmptyDescription>
            </EmptyHeader>
          </Empty>
        ) : items.length === 0 ? (
          <Empty>
            <EmptyHeader>
              <EmptyMedia variant="icon">
                <CompassIcon />
              </EmptyMedia>
              <EmptyTitle>{q ? "No public files match that search" : "No public files yet"}</EmptyTitle>
              <EmptyDescription>
                {q ? "Try a shorter or different name." : "Make one of your files public from “My files” and it will appear here."}
              </EmptyDescription>
            </EmptyHeader>
          </Empty>
        ) : (
          <Table>
            <TableHeader>
              <TableRow className="hover:bg-transparent">
                <TableHead>Name</TableHead>
                <TableHead className="hidden w-24 sm:table-cell">Size</TableHead>
                <TableHead className="hidden w-40 md:table-cell">Shared by</TableHead>
                <TableHead className="hidden w-28 text-right lg:table-cell">Downloads</TableHead>
                <TableHead className="w-10">
                  <span className="sr-only">Download</span>
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {items.map((file) => (
                <TableRow key={file.share_id}>
                  <TableCell className="max-w-0">
                    <div className="flex items-center gap-3">
                      {hasThumbnail(file.mime_type) ? (
                        <img src={publicThumbnailUrl(file.share_id)} alt="" loading="lazy" className="size-9 shrink-0 rounded-lg bg-muted object-cover" />
                      ) : (
                        <FileGlyph mime={file.mime_type} />
                      )}
                      <div className="min-w-0">
                        <p className="truncate font-medium" title={file.filename}>
                          {file.filename}
                        </p>
                        <p className="truncate text-xs text-muted-foreground">Made public {formatWhen(file.shared_at)}</p>
                      </div>
                    </div>
                  </TableCell>
                  <TableCell className="tabular hidden text-muted-foreground sm:table-cell">{formatBytes(file.size)}</TableCell>
                  <TableCell className="hidden truncate text-muted-foreground md:table-cell">{file.owner_name}</TableCell>
                  <TableCell className="tabular hidden text-right text-muted-foreground lg:table-cell">{file.download_count}</TableCell>
                  <TableCell>
                    <a
                      href={publicDownloadUrl(file.share_id)}
                      download={file.filename}
                      aria-label={`Download ${file.filename}`}
                      className={buttonVariants({ variant: "ghost", size: "icon-sm" })}
                      onClick={() => setTimeout(() => files.refetch(), 1500)}
                    >
                      <DownloadIcon />
                    </a>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </div>

      {(files.data?.total ?? 0) > 0 && (
        <div className="mt-3">
          <Pagination page={page} pageSize={PAGE_SIZE} total={files.data!.total} noun="files" onPageChange={setPage} />
        </div>
      )}
    </>
  );
}
