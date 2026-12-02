-- 3. Files: one row per upload, pointing at a blob.
CREATE TABLE IF NOT EXISTS files (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    blob_id UUID NOT NULL REFERENCES file_blobs(id) ON DELETE CASCADE,
    filename TEXT NOT NULL,
    folder VARCHAR(255) DEFAULT 'root',
    visibility VARCHAR(200) NOT NULL DEFAULT 'private',
    mime_type TEXT NOT NULL,
    size BIGINT NOT NULL,
    created_at TIMESTAMP DEFAULT NOW()
);
