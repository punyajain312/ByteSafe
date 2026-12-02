import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { api } from "@/lib/api";
import type { FileItem, Page, Recipient, StorageStats } from "@/lib/types";

export const PAGE_SIZE = 20;

export interface FileQuery {
  scope: "owned" | "shared";
  q: string;
  kind: string;
  visibility: string;
  sort: string;
  order: string;
  page: number;
}

function toSearch(query: FileQuery): string {
  const params = new URLSearchParams({
    sort: query.sort,
    order: query.order,
    page: String(query.page),
    page_size: String(PAGE_SIZE),
  });
  if (query.q) params.set("q", query.q);
  if (query.kind) params.set("kind", query.kind);
  if (query.scope === "shared") params.set("visibility", "shared");
  else {
    params.set("owned", "true");
    if (query.visibility) params.set("visibility", query.visibility);
  }
  return params.toString();
}

export function useFiles(query: FileQuery) {
  return useQuery({
    queryKey: ["files", query],
    queryFn: ({ signal }) => api<Page<FileItem>>(`/files?${toSearch(query)}`, { signal }),
    // Keep showing the current rows while the next page or search loads.
    placeholderData: keepPreviousData,
  });
}

/** After any change to files, the lists and the storage numbers are stale. */
export function useInvalidateFiles() {
  const queryClient = useQueryClient();
  return () =>
    Promise.all([
      queryClient.invalidateQueries({ queryKey: ["files"] }),
      queryClient.invalidateQueries({ queryKey: ["me", "stats"] }),
      queryClient.invalidateQueries({ queryKey: ["public"] }),
    ]);
}

export function useFileMutations() {
  const invalidate = useInvalidateFiles();
  const queryClient = useQueryClient();
  const options = { onSuccess: invalidate };

  return {
    rename: useMutation({
      mutationFn: ({ id, filename }: { id: string; filename: string }) =>
        api<void>(`/files/${id}`, { method: "PATCH", body: { filename } }),
      ...options,
    }),
    remove: useMutation({
      mutationFn: (id: string) => api<void>(`/files/${id}`, { method: "DELETE" }),
      ...options,
    }),
    bulk: useMutation({
      mutationFn: (body: { ids: string[]; action: "delete" | "publish" | "unpublish" }) =>
        api<{ affected: number }>("/files/bulk", { method: "POST", body }),
      ...options,
    }),
    publish: useMutation({
      mutationFn: (id: string) => api<{ share_id: string; url: string }>(`/files/${id}/public`, { method: "PUT" }),
      ...options,
    }),
    unpublish: useMutation({
      mutationFn: (id: string) => api<void>(`/files/${id}/public`, { method: "DELETE" }),
      ...options,
    }),
    share: useMutation({
      mutationFn: ({ id, email }: { id: string; email: string }) =>
        api<void>(`/files/${id}/shares`, { method: "POST", body: { email } }),
      onSuccess: (_data, { id }) =>
        Promise.all([invalidate(), queryClient.invalidateQueries({ queryKey: ["recipients", id] })]),
    }),
    unshare: useMutation({
      mutationFn: ({ id, email }: { id: string; email: string }) =>
        api<void>(`/files/${id}/shares?email=${encodeURIComponent(email)}`, { method: "DELETE" }),
      onSuccess: (_data, { id }) =>
        Promise.all([invalidate(), queryClient.invalidateQueries({ queryKey: ["recipients", id] })]),
    }),
  };
}

export function useRecipients(fileId: string | null) {
  return useQuery({
    queryKey: ["recipients", fileId],
    queryFn: () => api<{ items: Recipient[] }>(`/files/${fileId}/shares`),
    enabled: fileId !== null,
  });
}

export function shareUrl(shareId: string) {
  return `${window.location.origin}/s/${shareId}`;
}

export function useStorageStats() {
  return useQuery({ queryKey: ["me", "stats"], queryFn: () => api<StorageStats>("/me/stats") });
}
