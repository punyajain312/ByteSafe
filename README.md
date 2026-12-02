# ByteSafe

A file vault with content-addressed storage: identical files are stored once, no matter how many users upload them. Users can keep files private, publish them with a public link, or share them with one specific user.

- **Backend:** Go (standard library `net/http`), PostgreSQL
- **Frontend:** React, TypeScript, Vite
- **Live:** https://bytesafe.vercel.app

## How deduplication works

Every upload is streamed to a temp file while its SHA-256 hash is computed, so a large file is never held in memory. The hash is the file's identity:

| Table | One row per | Key columns |
|---|---|---|
| `file_blobs` | unique file content | `hash` (unique), `size`, `ref_count` |
| `files` | upload by a user | `user_id`, `blob_id`, `filename`, `visibility` |

- A new hash inserts a blob with `ref_count = 1` and keeps the bytes on disk, named by the hash.
- A hash that already exists only increments `ref_count`; the uploaded bytes are discarded.
- Deleting a file decrements `ref_count`. The bytes are removed only when it reaches zero.

Two users uploading the same new file at the same instant is the interesting case. A "check if it exists, then insert" approach lets both see "not found" and both insert. ByteSafe uses a single statement instead, and lets Postgres settle the race:

```sql
INSERT INTO file_blobs (hash, storage_path, size, ref_count)
VALUES ($1, $1, $2, 1)
ON CONFLICT (hash) DO UPDATE SET ref_count = file_blobs.ref_count + 1
RETURNING id, (xmax = 0)   -- true only if this statement inserted the row
```

`GET /stats` reports how much space this saves for the logged-in user.

## Sharing model

| Visibility | Who can download | How it is stored |
|---|---|---|
| `private` | the owner | just the `files` row |
| `public` | anyone with the link, no login | a row in `public_files`; its id is the share id |
| `shared` | one named user | the recipient gets their own `files` row pointing at the same blob |

Sharing with a user costs no extra storage: the recipient's row references the same blob and `ref_count` goes up by one. Revoking the share removes that row and gives the reference back.

## Security

- Passwords are hashed with bcrypt.
- JWTs are signed with HS256 using a secret read from the environment. The server refuses to start if `JWT_SECRET` is missing or shorter than 32 characters. Tokens with any other algorithm (including `none`) are rejected.
- Every query that reads or changes a file filters on the caller's user id. Asking for someone else's file returns `404`, the same as a file that does not exist.
- No account is created by a migration. The admin account is created at startup from `ADMIN_EMAIL` / `ADMIN_PASSWORD`.
- Uploads are capped (`MAX_UPLOAD_MB`, default 20). Downloads are always sent as attachments with `X-Content-Type-Options: nosniff`.
- Database errors are logged on the server and never returned to the client.

## Run it locally

With Docker:

```bash
git clone https://github.com/punyajain312/ByteSafe.git
cd ByteSafe
docker compose up --build        # Postgres + API on http://localhost:8080

cd frontend
cp .env.example .env
npm install
npm run dev                      # http://localhost:5173
```

Without Docker, you need Go 1.25+ and PostgreSQL 13+:

```bash
cd backend
cp .env.example .env             # set DB_DSN and JWT_SECRET (openssl rand -hex 32)
go run ./cmd/server              # applies database migrations on startup
```

## Tests

The tests are end-to-end: they start the real HTTP handler against a real Postgres database.

```bash
cd backend
TEST_DB_DSN='postgres://postgres:postgres@localhost:5432/bytesafe_test?sslmode=disable' \
  go test ./... -race -p 1
```

`TEST_DB_DSN` must point at a database that can be wiped. What they cover:

- signup validation, duplicate emails, login
- forged tokens: old secret, `alg: none`, wrong algorithm, expired
- deduplication, reference counting, and 12 concurrent uploads of the same content
- one user trying to read, share, change or delete another user's file
- public links, download counts, and revoking them
- sharing with a specific user and revoking it

## Configuration

| Variable | Required | Default | Purpose |
|---|---|---|---|
| `DB_DSN` | yes | | Postgres connection string |
| `JWT_SECRET` | yes | | token signing key, 32+ characters |
| `PORT` | | `8080` | port to listen on |
| `UPLOAD_DIR` | | `uploads` | where file contents are kept |
| `MAX_UPLOAD_MB` | | `20` | largest accepted upload request |
| `ALLOWED_ORIGINS` | | `http://localhost:5173` | comma-separated CORS allow-list |
| `PUBLIC_BASE_URL` | | `http://localhost:$PORT` | base URL used in share links |
| `ADMIN_EMAIL`, `ADMIN_PASSWORD` | | | create or reset an admin at startup |

## API

All routes except the first group need `Authorization: Bearer <token>`.

| Method | Path | Purpose |
|---|---|---|
| POST | `/signup`, `/login`, `/admin/login` | create an account, get a token |
| GET | `/public/list` | all public files |
| GET | `/public/file?id=<shareID>` | details of one public file |
| GET | `/public/download?id=<shareID>` | download a public file |
| GET | `/healthz` | health check (pings the database) |
| POST | `/upload` | multipart upload, field name `files` |
| GET | `/files` | the caller's files |
| GET | `/files/download?id=` | download one of the caller's files |
| DELETE | `/delete?id=` | delete a file |
| POST | `/files/bulk` | `{"file_ids": [...], "action": "delete" \| "public" \| "private"}` |
| POST | `/files/visibility?id=` | `{"visibility": "public" \| "private"}` |
| POST | `/share?id=`, `/unshare?id=` | make public (returns the link) or private |
| POST | `/partial-public/share` | `{"file_id", "email"}` share with one user |
| DELETE | `/partial-public/unshare` | revoke that share |
| GET | `/partial-public/file?id=` | who a file is shared with (owner only) |
| GET | `/partial-public/user` | shares addressed to the caller |
| POST | `/search` | filter by name, type, size, date |
| GET | `/suggest/files`, `/suggest/uploaders` | autocomplete |
| GET | `/stats` | storage saved by deduplication |
| GET | `/admin/users`, `/admin/files`, `/admin/stats` | admin only |

## Project layout

```
backend/
  cmd/server/        entry point: config, migrations, graceful shutdown
  internal/
    config/          environment variables
    auth/            JWT issue and verify
    middleware/      auth and admin checks
    handlers/        HTTP layer
    services/        business logic
    repo/            SQL
    storage/         file contents on disk, named by hash
    server/          route table, and the end-to-end tests
  migrations/        SQL, embedded in the binary
frontend/            React app
```

## Deployment

- **Frontend:** Vercel, root directory `frontend`, env `VITE_API_BASE_URL`.
- **Backend:** Render, described in `render.yaml`. Set `DB_DSN`, `JWT_SECRET`, `ALLOWED_ORIGINS` and `PUBLIC_BASE_URL` in the dashboard.

## Known limitations

- File contents live on the server's local disk. On a host without a persistent disk (such as Render's free tier), uploaded files are lost when the service restarts. Moving `internal/storage` to S3-compatible object storage is the next step.
- Tokens last one hour and there is no refresh token or logout-everywhere.
- There is no rate limiting on login.
- Deleting an original file does not remove copies already shared with other users.
