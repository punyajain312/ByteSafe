-- 1. Users
-- gen_random_uuid() is built into PostgreSQL 13+.
CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(100) NOT NULL,
    email TEXT UNIQUE NOT NULL,
    password_hash TEXT NOT NULL,
    role TEXT NOT NULL DEFAULT 'user',
    created_at TIMESTAMP DEFAULT NOW()
);
-- No accounts are created here. The admin account is created at startup from
-- the ADMIN_EMAIL / ADMIN_PASSWORD environment variables.
