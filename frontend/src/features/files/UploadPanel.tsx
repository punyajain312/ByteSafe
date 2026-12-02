import { CheckIcon, CopyCheckIcon, LinkIcon, XIcon } from "lucide-react";

import { Button } from "@/components/ui/button";
import { copyText } from "@/lib/clipboard";
import { formatBytes } from "@/lib/format";
import { cn } from "@/lib/utils";

import type { UploadTask } from "./useUploads";

interface Props {
  tasks: UploadTask[];
  active: boolean;
  onCancel: (id: number) => void;
  onClear: () => void;
}

function statusText(task: UploadTask): string {
  switch (task.status) {
    case "queued":
      return "Waiting";
    case "uploading":
      return `${Math.round(task.progress * 100)}%`;
    case "done":
      if (task.deduplicated) return "Already stored. No extra space used.";
      return task.visibility === "public" ? "Uploaded as public" : "Uploaded";
    case "cancelled":
      return "Cancelled";
    case "failed":
      return task.error ?? "Upload failed";
  }
}

/** Floating list of uploads in progress and just finished. */
export function UploadPanel({ tasks, active, onCancel, onClear }: Props) {
  if (tasks.length === 0) return null;
  const done = tasks.filter((t) => t.status === "done").length;

  return (
    <section
      aria-label="Uploads"
      className="fixed right-4 bottom-4 z-40 w-[min(24rem,calc(100vw-2rem))] overflow-hidden rounded-lg border bg-popover text-popover-foreground shadow-lg"
    >
      <header className="flex items-center justify-between gap-2 border-b px-3 py-2">
        <h2 className="tabular text-sm font-medium" aria-live="polite">
          {active ? `Uploading ${tasks.length - done} of ${tasks.length}` : `${done} of ${tasks.length} uploaded`}
        </h2>
        {!active && (
          <Button variant="ghost" size="sm" onClick={onClear}>
            Dismiss
          </Button>
        )}
      </header>
      <ul className="max-h-64 divide-y overflow-y-auto">
        {tasks.map((task) => {
          const busy = task.status === "queued" || task.status === "uploading";
          return (
            <li key={task.id} className="px-3 py-2">
              <div className="flex items-center gap-2">
                <div className="min-w-0 flex-1">
                  <p className="truncate text-sm">{task.name}</p>
                  <p
                    className={cn(
                      "text-xs text-muted-foreground",
                      task.status === "failed" && "text-destructive",
                      task.deduplicated && "text-primary",
                    )}
                  >
                    {formatBytes(task.size)} · {statusText(task)}
                  </p>
                </div>
                {task.status === "done" && task.url && (
                  <Button variant="ghost" size="icon-xs" aria-label={`Copy public link for ${task.name}`} onClick={() => copyText(task.url!, "Link copied")}>
                    <LinkIcon />
                  </Button>
                )}
                {task.status === "done" &&
                  (task.deduplicated ? (
                    <CopyCheckIcon className="size-4 text-primary" aria-hidden="true" />
                  ) : (
                    <CheckIcon className="size-4 text-primary" aria-hidden="true" />
                  ))}
                {busy && (
                  <Button variant="ghost" size="icon-xs" aria-label={`Cancel upload of ${task.name}`} onClick={() => onCancel(task.id)}>
                    <XIcon />
                  </Button>
                )}
              </div>
              {task.status === "uploading" && (
                <div className="mt-1.5 h-1 overflow-hidden rounded-full bg-muted">
                  <div className="h-full bg-primary transition-[width]" style={{ width: `${task.progress * 100}%` }} />
                </div>
              )}
            </li>
          );
        })}
      </ul>
    </section>
  );
}
