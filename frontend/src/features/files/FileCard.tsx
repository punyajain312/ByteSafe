import { UsersIcon } from "lucide-react";

import { FileThumb } from "@/components/FileThumb";
import { Checkbox } from "@/components/ui/checkbox";
import { VisibilityBadge } from "@/components/VisibilityBadge";
import { formatBytes, formatWhen } from "@/lib/format";
import type { FileItem } from "@/lib/types";
import { cn } from "@/lib/utils";

import { FileActions, type FileHandlers } from "./FileActions";

interface Props {
  file: FileItem;
  owned: boolean;
  selected: boolean;
  onSelect: (on: boolean) => void;
  handlers: FileHandlers;
  readOnly?: boolean;
}

/** One file in the grid view: preview on top, name and details below. */
export function FileCard({ file, owned, selected, onSelect, handlers, readOnly }: Props) {
  return (
    <li
      className={cn(
        "group/card relative overflow-hidden rounded-xl border bg-card transition-shadow hover:shadow-lift",
        selected && "border-primary ring-2 ring-primary/25",
      )}
    >
      {/* The preview is the main way in: it opens the file. */}
      <button
        type="button"
        onClick={() => handlers.open(file)}
        aria-label={`Open ${file.filename}`}
        className="block w-full focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none focus-visible:ring-inset"
      >
        <FileThumb fileId={file.id} mime={file.mime_type} variant="tile" />
      </button>

      {!readOnly && (
        <>
        {/* Always visible once selected or on touch screens; otherwise on hover or focus. */}
        <div
          className={cn(
            "absolute top-2 left-2 rounded-md bg-background/90 p-1 shadow-sm transition-opacity",
            selected ? "opacity-100" : "opacity-0 group-hover/card:opacity-100 focus-within:opacity-100 pointer-coarse:opacity-100",
          )}
        >
          <Checkbox aria-label={`Select ${file.filename}`} checked={selected} onCheckedChange={onSelect} className="block" />
        </div>
        </>
      )}
      {file.visibility === "public" && <VisibilityBadge visibility="public" className="absolute top-2 right-2 shadow-sm" />}

      <div className="flex items-start gap-1 border-t px-3 py-2.5">
        <div className="min-w-0 flex-1">
          <p className="truncate text-sm font-medium" title={file.filename}>
            {file.filename}
          </p>
          <p className="tabular flex items-center gap-1.5 truncate text-xs text-muted-foreground">
            <span>{formatBytes(file.size)}</span>
            <span aria-hidden="true">·</span>
            <span>{owned ? formatWhen(file.created_at) : `from ${file.shared_by ?? "a deleted file"}`}</span>
            {file.shared_with_count > 0 && (
              <span className="ml-auto inline-flex items-center gap-0.5 font-medium text-primary">
                <UsersIcon className="size-3" aria-hidden="true" />
                {file.shared_with_count}
                <span className="sr-only">{file.shared_with_count === 1 ? "person has access" : "people have access"}</span>
              </span>
            )}
          </p>
        </div>
        <FileActions file={file} owned={owned} handlers={handlers} readOnly={readOnly} className="-mr-1.5" />
      </div>
    </li>
  );
}
