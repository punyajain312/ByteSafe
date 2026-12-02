/// <reference types="vite/client" />

interface ImportMetaEnv {
  /** Origin of the API. Leave empty to use /api on the app's own origin. */
  readonly VITE_API_BASE_URL?: string;
  /** Optional: origin to send uploads to directly, bypassing /api forwarding. */
  readonly VITE_UPLOAD_API_URL?: string;
  readonly VITE_MAX_UPLOAD_MB?: string;
}
