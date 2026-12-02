-- 7. Refresh-token sessions, and timezone-aware timestamps.

-- One row per issued refresh token. Only the SHA-256 of the token is stored,
-- so a database leak does not hand out working sessions.
-- family_id groups a login and every token rotated from it: if an already
-- used token shows up again, the whole family is revoked.
-- used_at    = the token was exchanged for a new one (normal rotation)
-- revoked_at = the session was ended on purpose (logout, password change)
CREATE TABLE IF NOT EXISTS refresh_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    family_id UUID NOT NULL,
    token_hash TEXT UNIQUE NOT NULL,
    user_agent TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL,
    used_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS refresh_tokens_user_id_idx ON refresh_tokens (user_id);
CREATE INDEX IF NOT EXISTS refresh_tokens_family_id_idx ON refresh_tokens (family_id);

-- TIMESTAMP has no timezone, so the same value means different instants on
-- servers in different zones. Existing values were written in UTC.
ALTER TABLE users        ALTER COLUMN created_at TYPE TIMESTAMPTZ USING created_at AT TIME ZONE 'UTC';
ALTER TABLE files        ALTER COLUMN created_at TYPE TIMESTAMPTZ USING created_at AT TIME ZONE 'UTC';
ALTER TABLE public_files ALTER COLUMN created_at TYPE TIMESTAMPTZ USING created_at AT TIME ZONE 'UTC';
ALTER TABLE file_shares  ALTER COLUMN created_at TYPE TIMESTAMPTZ USING created_at AT TIME ZONE 'UTC';
ALTER TABLE users        ALTER COLUMN created_at SET NOT NULL;
ALTER TABLE files        ALTER COLUMN created_at SET NOT NULL;

-- Counters must never be NULL or negative.
UPDATE file_blobs   SET ref_count = 1 WHERE ref_count IS NULL;
UPDATE public_files SET download_count = 0 WHERE download_count IS NULL;
ALTER TABLE file_blobs   ALTER COLUMN ref_count SET NOT NULL;
ALTER TABLE public_files ALTER COLUMN download_count SET NOT NULL;

ALTER TABLE users DROP CONSTRAINT IF EXISTS users_role_check;
ALTER TABLE users ADD CONSTRAINT users_role_check CHECK (role IN ('user', 'admin'));
ALTER TABLE files DROP CONSTRAINT IF EXISTS files_visibility_check;
ALTER TABLE files ADD CONSTRAINT files_visibility_check CHECK (visibility IN ('private', 'public', 'shared'));

-- Case-insensitive filename search uses ILIKE '%term%'.
CREATE INDEX IF NOT EXISTS public_files_created_at_idx ON public_files (created_at DESC);
