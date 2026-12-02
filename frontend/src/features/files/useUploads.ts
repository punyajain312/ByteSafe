import { useCallback, useRef, useState } from "react";

import { ApiError, errorMessage, uploadFile } from "@/lib/api";
import { formatBytes } from "@/lib/format";

export const MAX_UPLOAD_BYTES = Number(import.meta.env.VITE_MAX_UPLOAD_MB ?? 25) * 1024 * 1024;
const CONCURRENT_UPLOADS = 3;

export interface UploadTask {
  id: number;
  name: string;
  size: number;
  status: "queued" | "uploading" | "done" | "failed" | "cancelled";
  progress: number; // 0..1
  /** true when the server already had these exact bytes */
  deduplicated?: boolean;
  error?: string;
}

/**
 * Runs uploads a few at a time and tracks each one's progress. Each file is
 * its own request, so one failure never takes the others down with it.
 */
export function useUploads(onFinished: () => void) {
  const [tasks, setTasks] = useState<UploadTask[]>([]);
  const nextId = useRef(1);
  const queue = useRef<{ id: number; file: File }[]>([]);
  const running = useRef(0);
  const controllers = useRef(new Map<number, AbortController>());

  const patch = useCallback((id: number, change: Partial<UploadTask>) => {
    setTasks((all) => all.map((t) => (t.id === id ? { ...t, ...change } : t)));
  }, []);

  const pump = useCallback(() => {
    while (running.current < CONCURRENT_UPLOADS && queue.current.length > 0) {
      const { id, file } = queue.current.shift()!;
      const controller = new AbortController();
      controllers.current.set(id, controller);
      running.current++;
      patch(id, { status: "uploading" });

      uploadFile(file, (progress) => patch(id, { progress }), controller.signal)
        .then((result) => patch(id, { status: "done", progress: 1, deduplicated: result.deduplicated }))
        .catch((err: unknown) => {
          if (err instanceof DOMException && err.name === "AbortError") {
            patch(id, { status: "cancelled" });
          } else {
            patch(id, { status: "failed", error: err instanceof ApiError ? err.message : errorMessage(err) });
          }
        })
        .finally(() => {
          controllers.current.delete(id);
          running.current--;
          onFinished();
          pump();
        });
    }
  }, [onFinished, patch]);

  const add = useCallback(
    (files: File[]) => {
      const created: UploadTask[] = files.map((file) => {
        const id = nextId.current++;
        // Catch oversized files here, before spending time sending them.
        if (file.size > MAX_UPLOAD_BYTES) {
          return {
            id,
            name: file.name,
            size: file.size,
            status: "failed",
            progress: 0,
            error: `Larger than the ${formatBytes(MAX_UPLOAD_BYTES)} upload limit`,
          };
        }
        queue.current.push({ id, file });
        return { id, name: file.name, size: file.size, status: "queued", progress: 0 };
      });
      setTasks((all) => [...all, ...created]);
      pump();
    },
    [pump],
  );

  const cancel = useCallback(
    (id: number) => {
      const controller = controllers.current.get(id);
      if (controller) controller.abort();
      else {
        queue.current = queue.current.filter((item) => item.id !== id);
        patch(id, { status: "cancelled" });
      }
    },
    [patch],
  );

  const clearFinished = useCallback(() => {
    setTasks((all) => all.filter((t) => t.status === "queued" || t.status === "uploading"));
  }, []);

  const active = tasks.some((t) => t.status === "queued" || t.status === "uploading");
  return { tasks, add, cancel, clearFinished, active };
}
