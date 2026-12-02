import { useQuery } from "@tanstack/react-query";

import { fetchObjectUrl } from "./api";
import { hasThumbnail } from "./format";

/** Loads the server-made preview of one of the caller's images. */
export function useThumbnail(fileId: string, mime: string) {
  return useQuery({
    queryKey: ["thumbnail", fileId],
    queryFn: ({ signal }) => fetchObjectUrl(`/files/${fileId}/thumbnail`, signal),
    enabled: hasThumbnail(mime),
    // A file's content never changes, so a preview never goes stale.
    staleTime: Infinity,
    gcTime: 10 * 60_000,
    retry: false,
  });
}
