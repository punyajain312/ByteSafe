import { ChevronLeftIcon, ChevronRightIcon } from "lucide-react";

import { Button } from "@/components/ui/button";

interface Props {
  page: number;
  pageSize: number;
  total: number;
  onPageChange: (page: number) => void;
  noun?: string;
}

export function Pagination({ page, pageSize, total, onPageChange, noun = "items" }: Props) {
  const pages = Math.max(Math.ceil(total / pageSize), 1);
  const first = total === 0 ? 0 : (page - 1) * pageSize + 1;
  const last = Math.min(page * pageSize, total);
  // "1 file", "2 files": every noun passed in is a regular plural.
  const label = total === 1 ? noun.replace(/s$/, "") : noun;

  return (
    <div className="tabular flex items-center justify-between gap-4 text-sm text-muted-foreground">
      <p>
        {total === 0 ? `No ${noun}` : `${first}–${last} of ${total} ${label}`}
      </p>
      {pages > 1 && (
        <div className="flex items-center gap-2">
          <span>
            Page {page} of {pages}
          </span>
          <Button variant="outline" size="icon-sm" aria-label="Previous page" disabled={page <= 1} onClick={() => onPageChange(page - 1)}>
            <ChevronLeftIcon />
          </Button>
          <Button variant="outline" size="icon-sm" aria-label="Next page" disabled={page >= pages} onClick={() => onPageChange(page + 1)}>
            <ChevronRightIcon />
          </Button>
        </div>
      )}
    </div>
  );
}
