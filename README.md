# ByteSafe

A file vault with content-addressed storage: identical files are stored once, no matter how many users upload them. Files are private by default and can be shared with one person or through a public link.

- **Backend:** Go (standard library `net/http`), PostgreSQL
- **Frontend:** React, TypeScript, Vite, Tailwind CSS, shadcn/ui, TanStack Query
- **Live:** https://bytesafe.vercel.app

## What it does

- Upload by drag and drop, with per-file progress and cancel
- Search, filter by type and visibility, sort, paginate, rename, bulk actions
- Share a file with a person by email, see who has access, and revoke it
- Public links that work without signing in, with download counts
- Storage view showing how much space deduplication saves
- Admin area: server-wide stats, user and file management, moderation
- Light and dark themes, usable on a phone

## How deduplication works

Every upload is streamed to a temp file while its SHA-256 hash is computed, so a large file is never held in memory. The hash is the file's identity:

| Table | One row per | Key columns |
|---|---|---|
| `file_blobs` | unique file content | `hash` (unique), `size`, `ref_count` |
| `files` | upload by a user | `user_id`, `blob_id`, `filename`, `visibility` |

- A new hash inserts a blob with `ref_count = 1` and keeps the bytes on disk, named by the hash.
- A hash that already exists only increments `ref_count`; the uploaded bytes are discarded.
- Deleting a file decrements `ref_count`. The bytes are removed only when it reaches zero.

Two users uploading the same new file at the same instant is the interesting case. "Check if it exists, then insert" lets both see "not found" and both insert. ByteSafe uses a single statement and lets Postgres settle the race:

```sql
INSERT INTO file_blobs (hash, storage_path, size, ref_count)
VALUES ($1, $1, $2, 1)
ON CONFLICT (hash) DO UPDATE SET ref_count = file_blobs.ref_count + 1
RETURNING id, (xmax = 0)   -- true only if this statement inserted the row
```

Sharing with a person reuses the same idea: the recipient gets their own `files` row pointing at the same blob, so a share costs no storage.

## Sessions

- Signing in returns a 15-minute access token (a JWT, HS256) in the response body and a 30-day refresh token in an `HttpOnly` cookie.
- The frontend keeps the access token in memory only. After a page reload it uses the cookie to get a new one.
- A refresh token works once. Using it returns a new one (rotation). The server stores only SHA-256 hashes of refresh tokens.
- If a refresh token that was already used shows up again, every token from that login is revoked. Two browser tabs refreshing at the same moment are told to retry instead.
- Changing your password signs out every other device.
- The frontend calls the API through `/api` on its own origin (the Vite dev server and Vercel both forward it), so the cookie is first-party and needs no cross-site exceptions.

## Security

- Passwords are hashed with bcrypt. Sign-in takes the same time whether or not the email exists.
- The server refuses to start if `JWT_SECRET` is missing or shorter than 32 characters. Tokens with any other algorithm, including `none`, are rejected.
- Every query that reads or changes a file filters on the caller's user id. Asking for someone else's file returns `404`, the same as a file that does not exist.
- Admin routes read the role from the database on every request, so removing admin access takes effect immediately.
- Cookie-authenticated routes reject requests from other origins (CSRF).
- No account is created by a migration. The admin account comes from `ADMIN_EMAIL` and `ADMIN_PASSWORD` at startup. The last admin cannot be demoted or deleted.
- A file's type comes from its extension, not from the `Content-Type` the client sends. Downloads are always attachments with `nosniff`.
- Database errors are logged with a request id and never returned to the client.

## Rate limiting

Token buckets held in memory, keyed by client IP or by account:

| Limit | Key | Burst | Refill |
|---|---|---|---|
| All API requests | IP | 120 | 2 per second |
| Sign up, sign in, change password | IP | 10 | 10 per minute |
| Sign in | account email | 8 | 2 per minute |
| Refresh and sign out | IP | 60 | 1 per second |

A limited request gets `429` with a `Retry-After` header. The client IP is read from `X-Forwarded-For` by counting `TRUSTED_PROXIES` entries from the right, so a client cannot dodge a limit by sending its own header.

## Run it locally

You need Go 1.25+, Node 22+ and PostgreSQL 13+.

```bash
git clone https://github.com/punyajain312/ByteSafe.git
cd ByteSafe

# 1. API on http://localhost:8080 (applies database migrations on startup)
cd backend
cp .env.example .env            # set DB_DSN and JWT_SECRET (openssl rand -hex 32)
go run ./cmd/server

# 2. App on http://localhost:5173 (forwards /api to the API)
cd ../frontend
npm install
npm run dev
```

Set `ADMIN_EMAIL` and `ADMIN_PASSWORD` in `backend/.env` to get an admin account.

With Docker, `docker compose up --build` starts Postgres and the API; then run the frontend as in step 2.

## Tests

**API tests** start the real HTTP handler against a real Postgres database:

```bash
cd backend
TEST_DB_DSN='postgres://postgres:postgres@localhost:5432/bytesafe_test?sslmode=disable' \
  go test ./... -race -p 1
```

`TEST_DB_DSN` must point at a database that can be wiped. They cover:

- sign up, sign in, refresh rotation, token replay, sign out, password change
- forged tokens: old secret, `alg: none`, wrong algorithm, expired, no expiry
- deduplication, reference counting, concurrent uploads and concurrent deletes of the same content
- upload limits, path-traversal filenames, spoofed content types
- search, filters, sorting, paging, rename, bulk actions
- one user trying every route against another user's file
- public links, per-person sharing, and revoking both
- every admin route as a normal user, role changes, deleting a user and releasing their storage
- rate limits, the trusted-proxy rule, CORS and error shapes

**Browser test** drives the running app with Playwright:

```bash
cd e2e
npm install && npx playwright install chromium
ADMIN_EMAIL=... ADMIN_PASSWORD=... node smoke.mjs
```

## API

All paths are under `/api/v1`. Errors have one shape: `{"error": {"code": "...", "message": "..."}}`.

| Method | Path | Purpose |
|---|---|---|
| POST | `/auth/signup`, `/auth/login` | start a session |
| POST | `/auth/refresh`, `/auth/logout` | rotate or end it (cookie) |
| GET, PATCH | `/me` | profile |
| POST | `/me/password` | change password |
| GET | `/me/stats` | storage used and saved |
| GET | `/files` | list: `q`, `kind`, `visibility`, `owned`, `sort`, `order`, `page`, `page_size` |
| POST | `/files` | multipart upload, field `files` |
| PATCH, DELETE | `/files/{id}` | rename, delete |
| GET | `/files/{id}/download` | download |
| POST | `/files/bulk` | `{"ids": [...], "action": "delete" \| "publish" \| "unpublish"}` |
| PUT, DELETE | `/files/{id}/public` | turn the public link on or off |
| GET, POST, DELETE | `/files/{id}/shares` | list, add, remove people |
| GET | `/public/files`, `/public/files/{shareID}` | public list and details, no sign-in |
| GET | `/public/files/{shareID}/download` | public download |
| GET | `/admin/stats`, `/admin/users`, `/admin/files` | admin lists |
| PATCH, DELETE | `/admin/users/{id}` | change role, delete account |
| DELETE | `/admin/files/{id}`, `/admin/files/{id}/public` | delete or take down |

`GET /healthz` checks the database.

## Project layout

```
backend/
  cmd/server/         entry point: config, migrations, graceful shutdown
  internal/
    config/           environment variables
    apperr/           error kinds shared by all layers
    auth/             access and refresh tokens
    httpapi/          routes, middleware, handlers, and the API tests
    service/          business rules, no HTTP
    store/            all SQL
    storage/          file contents on disk, named by hash
    models/           shared data shapes
  migrations/         SQL, embedded in the binary
frontend/src/
  lib/                API client with token refresh, formatting
  auth/               session context and route guards
  features/files/     file list, upload queue, share and rename dialogs
  admin/              admin pages
  pages/              landing, sign in, public link, settings
  components/         shared pieces; components/ui is generated by shadcn
e2e/                  browser smoke test
```

## Configuration

Backend variables are documented in `backend/.env.example`. The two required ones are `DB_DSN` and `JWT_SECRET`.

## Deployment

- **Frontend:** Vercel, root directory `frontend`. `frontend/vercel.json` forwards `/api/*` to the API.
- **Backend:** Render, described in `render.yaml`. Set `DB_DSN`, `JWT_SECRET`, `APP_URL`, `TRUSTED_PROXIES`, `ADMIN_EMAIL` and `ADMIN_PASSWORD` in the dashboard.

## Known limitations

- File contents live on the server's local disk. On a host without a persistent disk (such as Render's free tier), uploaded files are lost when the service restarts. Moving `internal/storage` to S3-compatible object storage is the next step.
- Rate limits are per server process. Running several servers would need a shared store such as Redis.
- Downloads of your own files are loaded into browser memory before saving, which is fine at the 25 MB limit but would not suit very large files.
- There is no email verification or password reset, since both need an email service.
- Deleting an original file does not remove copies already shared with other people.
