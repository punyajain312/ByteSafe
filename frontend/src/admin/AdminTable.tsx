import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { SearchIcon } from "lucide-react";
import { useEffect, useState, type ReactNode } from "react";

import { Pagination } from "@/components/Pagination";
import { Button } from "@/components/ui/button";
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { api, errorMessage } from "@/lib/api";
import type { Page } from "@/lib/types";
import { cn } from "@/lib/utils";

const PAGE_SIZE = 20;

interface Props<T> {
  /** e.g. "users": used in the query key, the API path and the labels */
  resource: "users" | "files";
  searchLabel: string;
  children: (items: T[]) => ReactNode;
}

/** Search box, loading/error/empty states and paging shared by the admin lists. */
export function AdminTable<T>({ resource, searchLabel, children }: Props<T>) {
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

  const list = useQuery({
    queryKey: ["admin", resource, q, page],
    queryFn: ({ signal }) =>
      api<Page<T>>(`/admin/${resource}?${new URLSearchParams({ q, page: String(page), page_size: String(PAGE_SIZE) })}`, { signal }),
    placeholderData: keepPreviousData,
  });
  const items = list.data?.items ?? [];

  return (
    <>
      <div className="relative mb-3 max-w-xs">
        <SearchIcon className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground" aria-hidden="true" />
        <Input type="search" aria-label={searchLabel} placeholder={searchLabel} value={search} onChange={(e) => setSearch(e.target.value)} className="pl-8" />
      </div>

      <div className={cn("overflow-hidden rounded-lg border bg-card transition-opacity", list.isPlaceholderData && "opacity-60")}>
        {list.isPending ? (
          <div className="space-y-px p-3" role="status" aria-label={`Loading ${resource}`}>
            {Array.from({ length: 6 }, (_, i) => (
              <Skeleton key={i} className="h-11" />
            ))}
          </div>
        ) : list.isError ? (
          <Empty>
            <EmptyHeader>
              <EmptyTitle>Couldn't load {resource}</EmptyTitle>
              <EmptyDescription>{errorMessage(list.error)}</EmptyDescription>
            </EmptyHeader>
            <EmptyContent>
              <Button variant="outline" onClick={() => list.refetch()}>
                Try again
              </Button>
            </EmptyContent>
          </Empty>
        ) : items.length === 0 ? (
          <Empty>
            <EmptyHeader>
              <EmptyTitle>{q ? `No ${resource} match “${q}”` : `No ${resource} yet`}</EmptyTitle>
              {q && <EmptyDescription>Try a shorter or different search.</EmptyDescription>}
            </EmptyHeader>
          </Empty>
        ) : (
          children(items)
        )}
      </div>

      {(list.data?.total ?? 0) > 0 && (
        <div className="mt-3">
          <Pagination page={page} pageSize={PAGE_SIZE} total={list.data!.total} noun={resource} onPageChange={setPage} />
        </div>
      )}
    </>
  );
}
