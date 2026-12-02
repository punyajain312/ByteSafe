import { useQuery } from "@tanstack/react-query";

import { api } from "./api";
import type { Meta } from "./types";

const FALLBACK: Meta = { max_upload_bytes: 25 * 1024 * 1024, demo: null };

/** Server settings. Falls back to sensible values until they have loaded. */
export function useMeta(): Meta {
  const meta = useQuery({
    queryKey: ["meta"],
    queryFn: () => api<Meta>("/meta", { auth: false }),
    staleTime: Infinity,
  });
  return meta.data ?? FALLBACK;
}
