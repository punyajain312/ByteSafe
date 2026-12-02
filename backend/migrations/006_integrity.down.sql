DROP INDEX IF EXISTS files_blob_id_idx;
DROP INDEX IF EXISTS files_user_id_created_at_idx;
DROP INDEX IF EXISTS file_shares_file_email_key;
DROP INDEX IF EXISTS public_files_file_id_key;
ALTER TABLE files DROP COLUMN IF EXISTS shared_from;
