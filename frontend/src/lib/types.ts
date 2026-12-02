export type Role = "user" | "admin";
export type Visibility = "private" | "public" | "shared";
export type FileKind = "image" | "video" | "audio" | "document" | "archive" | "other";

export interface User {
  id: string;
  name: string;
  email: string;
  role: Role;
  created_at: string;
}

export interface Session {
  access_token: string;
  expires_in: number;
  user: User;
}

export interface Page<T> {
  items: T[];
  total: number;
  page: number;
  page_size: number;
}

export interface FileItem {
  id: string;
  filename: string;
  mime_type: string;
  size: number;
  visibility: Visibility;
  created_at: string;
  share_id: string | null;
  download_count: number;
  shared_by: string | null;
  shared_with_count: number;
}

export interface UploadResult {
  id: string;
  filename: string;
  size: number;
  deduplicated: boolean;
  visibility: Visibility;
  /** Set when the file was uploaded as public. */
  share_id: string | null;
  url: string | null;
}

export interface Recipient {
  email: string;
  name: string;
  shared_at: string;
}

export interface PublicFile {
  share_id: string;
  filename: string;
  mime_type: string;
  size: number;
  owner_name: string;
  download_count: number;
  shared_at: string;
}

export interface StorageStats {
  file_count: number;
  logical_bytes: number;
  physical_bytes: number;
  saved_bytes: number;
  public_count: number;
  shared_with_me_count: number;
}

export interface AdminUser extends User {
  file_count: number;
  storage_bytes: number;
}

export interface AdminFile {
  id: string;
  filename: string;
  mime_type: string;
  size: number;
  visibility: Visibility;
  owner_id: string;
  owner_email: string;
  download_count: number;
  created_at: string;
}

export interface AdminStats {
  user_count: number;
  file_count: number;
  blob_count: number;
  logical_bytes: number;
  physical_bytes: number;
  saved_bytes: number;
  public_count: number;
  total_downloads: number;
  uploads_by_day: { day: string; count: number; bytes: number }[];
  by_kind: { kind: FileKind; count: number; bytes: number }[];
  top_users: AdminUser[];
  recent_files: AdminFile[];
}

/** Server settings the frontend needs, from GET /meta. */
export interface Meta {
  max_upload_bytes: number;
  /** The most one account may hold in total. */
  max_account_bytes: number;
  /** Present when the server has sample data and a shared account to try. */
  demo: { email: string; password: string } | null;
}
