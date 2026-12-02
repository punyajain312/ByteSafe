-- 2. File blobs: one row per unique file content, shared by every upload of it.
CREATE TABLE IF NOT EXISTS file_blobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hash TEXT UNIQUE NOT NULL,          -- SHA-256 of the content
    storage_path TEXT NOT NULL,
    size BIGINT NOT NULL,
    ref_count INT DEFAULT 1             -- how many rows in "files" point here
);
