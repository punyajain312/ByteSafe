import { useQuery } from "@tanstack/react-query";

import { api } from "./api";
import type { Meta } from "./types";

const FALLBACK: Meta = { max_upload_bytes: 25 * 1024 * 1024, max_account_bytes: 250 * 1024 * 1024, demo: null };

/** Server settings. Falls back to sensible values until they have loaded. */
export function useMeta(): Meta {
  const meta = useQuery({
    queryKey: ["meta"],
    queryFn: () => api<Meta>("/meta", { auth: false }),
    staleTime: Infinity,
  });
  return meta.data ?? FALLBACK;
}

/**
 * True when the signed-in user is the shared demo account, which may look at
 * everything but change nothing. The server enforces this; the interface
 * uses it to hide controls that would only produce an error.
 */
export function useIsDemo(email: string | undefined): boolean {
  const { demo } = useMeta();
  return demo !== null && email === demo.email;
}
