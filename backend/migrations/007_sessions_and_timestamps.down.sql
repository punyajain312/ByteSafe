DROP INDEX IF EXISTS public_files_created_at_idx;
ALTER TABLE files DROP CONSTRAINT IF EXISTS files_visibility_check;
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_role_check;
DROP TABLE IF EXISTS refresh_tokens;
