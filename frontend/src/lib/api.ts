import type { Session, UploadResult } from "./types";

// The app always calls /api on its own origin, and the dev server
// (vite.config.ts) or the host (vercel.json) forwards that to the Go API.
// This is deliberate, not a default: the refresh cookie is only stored and
// sent when the API is on the same site as the page. Pointing the browser
// straight at another API address would silently break staying signed in.
const BASE = "/api/v1";

// Uploads can be sent straight to the API's own address instead of through the
// host's /api forwarding, for hosts whose forwarding limits request size.
// They authenticate with the bearer token only, so no cookie is involved.
const UPLOAD_BASE = import.meta.env.VITE_UPLOAD_API_URL ? import.meta.env.VITE_UPLOAD_API_URL + "/api/v1" : BASE;

export class ApiError extends Error {
  status: number;
  code: string;
  retryAfter: number | null;

  constructor(status: number, code: string, message: string, retryAfter: number | null = null) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
    this.retryAfter = retryAfter;
  }
}

/** A message safe to show a user, whatever was thrown. */
export function errorMessage(err: unknown): string {
  if (err instanceof ApiError) {
    if (err.status === 429 && err.retryAfter) {
      return `Too many attempts. Try again in ${err.retryAfter} seconds.`;
    }
    return err.message;
  }
  return "Can't reach the server. Check your connection and try again.";
}

// The access token lives only in memory. A page reload loses it on purpose:
// the app then asks for a new one using the HttpOnly refresh cookie, which
// JavaScript (and so any injected script) cannot read.
let accessToken: string | null = null;
let accessTokenExpiresAt = 0;
let onSessionEnded: (() => void) | null = null;

export function setSessionEndedHandler(handler: () => void) {
  onSessionEnded = handler;
}

export function adoptSession(session: Session) {
  accessToken = session.access_token;
  accessTokenExpiresAt = Date.now() + session.expires_in * 1000;
}

export function clearSession() {
  accessToken = null;
  accessTokenExpiresAt = 0;
}

async function toApiError(res: Response): Promise<ApiError> {
  let code = "unknown";
  let message = "Something went wrong. Try again.";
  try {
    const body = await res.json();
    if (body?.error) {
      code = body.error.code ?? code;
      message = body.error.message ?? message;
    }
  } catch {
    // Not JSON (for example a proxy error page): keep the generic message.
  }
  const retryAfter = Number(res.headers.get("Retry-After"));
  return new ApiError(res.status, code, message, Number.isFinite(retryAfter) && retryAfter > 0 ? retryAfter : null);
}

const sleep = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));

// Only one refresh runs at a time. If ten requests fail with 401 together,
// they all wait on the same promise instead of each spending the refresh token.
let refreshing: Promise<Session | null> | null = null;

export function refreshSession(): Promise<Session | null> {
  refreshing ??= doRefresh().finally(() => {
    refreshing = null;
  });
  return refreshing;
}

async function doRefresh(): Promise<Session | null> {
  for (let attempt = 0; attempt < 4; attempt++) {
    const res = await fetch(`${BASE}/auth/refresh`, { method: "POST", credentials: "include" });
    if (res.ok) {
      const session = (await res.json()) as Session;
      adoptSession(session);
      return session;
    }
    // 409: another tab refreshed a moment ago. The browser now holds that
    // tab's new cookie, so trying again shortly will succeed.
    if (res.status === 409) {
      await sleep(250 * (attempt + 1));
      continue;
    }
    if (res.status === 401) {
      clearSession();
      return null;
    }
    throw await toApiError(res);
  }
  clearSession();
  return null;
}

interface RequestOptions {
  method?: string;
  body?: unknown;
  /** false for endpoints that need no sign-in */
  auth?: boolean;
  signal?: AbortSignal;
}

async function send(path: string, opts: RequestOptions): Promise<Response> {
  const headers: Record<string, string> = {};
  if (opts.body !== undefined) headers["Content-Type"] = "application/json";
  if (opts.auth !== false && accessToken) headers["Authorization"] = `Bearer ${accessToken}`;
  return fetch(BASE + path, {
    method: opts.method ?? "GET",
    headers,
    body: opts.body === undefined ? undefined : JSON.stringify(opts.body),
    credentials: "include",
    signal: opts.signal,
  });
}

/** Calls the API. On an expired access token it refreshes once and retries. */
async function raw(path: string, opts: RequestOptions = {}): Promise<Response> {
  const needsAuth = opts.auth !== false;
  // Refresh a little early so a request does not go out with a dying token.
  if (needsAuth && accessToken && Date.now() > accessTokenExpiresAt - 15_000) {
    await refreshSession();
  }

  let res = await send(path, opts);
  if (res.status === 401 && needsAuth) {
    const session = await refreshSession();
    if (!session) {
      onSessionEnded?.();
      throw new ApiError(401, "session_expired", "Your session has expired. Sign in again.");
    }
    res = await send(path, opts);
  }
  if (!res.ok) throw await toApiError(res);
  return res;
}

export async function api<T>(path: string, opts: RequestOptions = {}): Promise<T> {
  const res = await raw(path, opts);
  if (res.status === 204) return undefined as T;
  return (await res.json()) as T;
}

/**
 * Fetches something that needs the caller's token (a thumbnail, a preview) and
 * returns a local URL for it. An <img src> cannot send an Authorization
 * header, so the bytes are fetched here and handed to the image as a blob.
 */
export async function fetchObjectUrl(path: string, signal?: AbortSignal): Promise<string> {
  const res = await raw(path, { signal });
  return URL.createObjectURL(await res.blob());
}

/** Fetches a file's bytes with the caller's token. */
export async function fetchBlob(path: string, signal?: AbortSignal): Promise<Blob> {
  return (await raw(path, { signal })).blob();
}

/** Fetches a file with the caller's token and saves it through the browser. */
export async function downloadWithAuth(path: string, filename: string) {
  const res = await raw(path);
  saveBlob(await res.blob(), filename);
}

function saveBlob(blob: Blob, filename: string) {
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = filename;
  document.body.appendChild(link);
  link.click();
  link.remove();
  // Give the browser a moment to start the save before freeing the memory.
  setTimeout(() => URL.revokeObjectURL(url), 10_000);
}

export function publicDownloadUrl(shareId: string) {
  return `${BASE}/public/files/${shareId}/download`;
}

export function publicThumbnailUrl(shareId: string) {
  return `${BASE}/public/files/${shareId}/thumbnail`;
}

/**
 * Uploads one file. fetch() cannot report upload progress, so this uses
 * XMLHttpRequest, which can.
 */
export async function uploadFile(
  file: File,
  visibility: "private" | "public",
  onProgress: (fraction: number) => void,
  signal?: AbortSignal,
): Promise<UploadResult> {
  if (!accessToken || Date.now() > accessTokenExpiresAt - 30_000) {
    const session = await refreshSession();
    if (!session) {
      onSessionEnded?.();
      throw new ApiError(401, "session_expired", "Your session has expired. Sign in again.");
    }
  }

  return new Promise<UploadResult>((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open("POST", `${UPLOAD_BASE}/files?visibility=${visibility}`);
    xhr.setRequestHeader("Authorization", `Bearer ${accessToken}`);
    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable) onProgress(e.loaded / e.total);
    };
    xhr.onerror = () => reject(new Error("network"));
    xhr.onabort = () => reject(new DOMException("Upload cancelled", "AbortError"));
    xhr.onload = () => {
      let body: { files?: UploadResult[]; error?: { code: string; message: string } } = {};
      try {
        body = JSON.parse(xhr.responseText);
      } catch {
        // fall through to the generic error below
      }
      if (xhr.status >= 200 && xhr.status < 300 && body.files?.[0]) {
        resolve(body.files[0]);
        return;
      }
      const tooLarge = xhr.status === 413;
      reject(
        new ApiError(
          xhr.status,
          body.error?.code ?? (tooLarge ? "too_large" : "unknown"),
          body.error?.message ?? (tooLarge ? "This file is larger than the upload limit." : "Upload failed. Try again."),
        ),
      );
    };
    signal?.addEventListener("abort", () => xhr.abort());

    const form = new FormData();
    form.append("files", file);
    xhr.send(form);
  });
}
