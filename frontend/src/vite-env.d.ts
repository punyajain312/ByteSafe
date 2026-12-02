/// <reference types="vite/client" />

interface ImportMetaEnv {
  /** Optional: origin to send uploads to directly, bypassing /api forwarding. */
  readonly VITE_UPLOAD_API_URL?: string;
}
