-- 6. Constraints and indexes that make sharing safe under concurrency.

-- A copy created by "share with user" remembers which file it came from,
-- so revoking the share can remove exactly that copy.
ALTER TABLE files ADD COLUMN IF NOT EXISTS shared_from UUID REFERENCES files(id) ON DELETE SET NULL;

-- One public share per file. Remove duplicates first so the index can be built.
DELETE FROM public_files a USING public_files b
WHERE a.file_id = b.file_id AND a.ctid > b.ctid;
CREATE UNIQUE INDEX IF NOT EXISTS public_files_file_id_key ON public_files (file_id);

-- One share per (file, recipient).
DELETE FROM file_shares a USING file_shares b
WHERE a.file_id = b.file_id AND a.shared_with_email = b.shared_with_email AND a.ctid > b.ctid;
CREATE UNIQUE INDEX IF NOT EXISTS file_shares_file_email_key ON file_shares (file_id, shared_with_email);

-- "My files" is always filtered by user and sorted by newest first.
CREATE INDEX IF NOT EXISTS files_user_id_created_at_idx ON files (user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS files_blob_id_idx ON files (blob_id);

-- Every file marked public must have a public share row, and the reverse.
INSERT INTO public_files (file_id, owner_id)
SELECT id, user_id FROM files WHERE visibility = 'public'
ON CONFLICT (file_id) DO NOTHING;
DELETE FROM public_files pf USING files f
WHERE pf.file_id = f.id AND f.visibility <> 'public';

-- Blobs are now located by hash alone.
UPDATE file_blobs SET storage_path = hash WHERE storage_path <> hash;

-- Early versions of 001 shipped a default admin with a known password.
-- Remove it if it is still unchanged.
DELETE FROM users
WHERE email = 'admin@gmail.com'
  AND password_hash = '$2a$10$1CXqLl/ldmhSVNX4RyKC7.mtWAxTsmuKkQ3SOaPyHhzNxpAo2NGu6';
