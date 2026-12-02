package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/punyajain312/bytesafe/backend/internal/apperr"
	"github.com/punyajain312/bytesafe/backend/internal/models"
)

var (
	ErrRecipientNotFound = apperr.New(apperr.KindNotFound, "recipient_not_found", "No ByteSafe account uses that email")
	ErrShareWithSelf     = apperr.Invalid("You already own this file")
)

// ShareWithUser gives another user access to a file the caller owns.
//
// The recipient gets their own row in "files" pointing at the same blob, so
// the bytes are stored once and the blob's ref_count goes up by one.
func (s *Store) ShareWithUser(ctx context.Context, ownerID, fileID, email string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		// The file must be an original owned by the caller. FOR UPDATE keeps
		// it from being deleted while we create a copy pointing at its blob.
		var blobID, filename, mimeType string
		var size int64
		err := tx.QueryRowContext(ctx, `
            SELECT blob_id, filename, mime_type, size FROM files
            WHERE id = $1 AND user_id = $2 AND shared_from IS NULL AND visibility <> 'shared'
            FOR UPDATE
        `, fileID, ownerID).Scan(&blobID, &filename, &mimeType, &size)
		if err != nil {
			return translate(err)
		}

		var recipientID string
		err = tx.QueryRowContext(ctx, `SELECT id FROM users WHERE email = $1`, email).Scan(&recipientID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrRecipientNotFound
		}
		if err != nil {
			return err
		}
		if recipientID == ownerID {
			return ErrShareWithSelf
		}

		// Sharing the same file with the same person twice is a no-op.
		res, err := tx.ExecContext(ctx, `
            INSERT INTO file_shares (file_id, shared_with_email) VALUES ($1, $2)
            ON CONFLICT (file_id, shared_with_email) DO NOTHING
        `, fileID, email)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil
		}

		if _, err := tx.ExecContext(ctx, `
            INSERT INTO files (user_id, blob_id, filename, visibility, mime_type, size, shared_from)
            VALUES ($1, $2, $3, 'shared', $4, $5, $6)
        `, recipientID, blobID, filename, mimeType, size, fileID); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE file_blobs SET ref_count = ref_count + 1 WHERE id = $1`, blobID)
		return err
	})
}

// Unshare revokes a share: it removes the share record and the recipient's copy.
func (s *Store) Unshare(ctx context.Context, ownerID, fileID, email string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		var owned bool
		if err := tx.QueryRowContext(ctx, `
            SELECT EXISTS (SELECT 1 FROM files WHERE id = $1 AND user_id = $2)
        `, fileID, ownerID).Scan(&owned); err != nil {
			return translate(err)
		}
		if !owned {
			return apperr.NotFound
		}

		if _, err := tx.ExecContext(ctx, `
            DELETE FROM file_shares WHERE file_id = $1 AND shared_with_email = $2
        `, fileID, email); err != nil {
			return err
		}

		// Remove the recipient's copy, if they have not already deleted it,
		// and give back the blob reference it held. The owner still holds
		// one, so the count cannot reach zero here.
		_, err := tx.ExecContext(ctx, `
            WITH removed AS (
                DELETE FROM files
                WHERE shared_from = $1
                  AND user_id = (SELECT id FROM users WHERE email = $2)
                RETURNING blob_id
            )
            UPDATE file_blobs b
            SET ref_count = b.ref_count - (SELECT COUNT(*) FROM removed WHERE removed.blob_id = b.id)
            WHERE b.id IN (SELECT blob_id FROM removed)
        `, fileID, email)
		return err
	})
}

// Recipients lists who a file is shared with. Only the owner may ask.
func (s *Store) Recipients(ctx context.Context, ownerID, fileID string) ([]models.Recipient, error) {
	rows, err := s.db.QueryContext(ctx, `
        SELECT fs.shared_with_email, COALESCE(u.name, ''), fs.created_at
        FROM file_shares fs
        JOIN files f      ON f.id = fs.file_id
        LEFT JOIN users u ON u.email = fs.shared_with_email
        WHERE fs.file_id = $1 AND f.user_id = $2
        ORDER BY fs.created_at
    `, fileID, ownerID)
	if err != nil {
		if isPgCode(err, pgInvalidText) {
			return []models.Recipient{}, nil
		}
		return nil, err
	}
	defer rows.Close()

	out := []models.Recipient{}
	for rows.Next() {
		var r models.Recipient
		if err := rows.Scan(&r.Email, &r.Name, &r.SharedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ---- public files: anyone can list and download these ----

const publicFileQuery = `
    SELECT pf.id, f.filename, f.mime_type, f.size, u.name, pf.download_count, pf.created_at
    FROM public_files pf
    JOIN files f ON f.id = pf.file_id
    JOIN users u ON u.id = pf.owner_id
    WHERE f.visibility = 'public'`

func (s *Store) ListPublic(ctx context.Context, query string, limit, offset int) ([]models.PublicFile, int, error) {
	var total int
	if err := s.db.QueryRowContext(ctx, `
        SELECT COUNT(*) FROM public_files pf JOIN files f ON f.id = pf.file_id
        WHERE f.visibility = 'public' AND f.filename ILIKE $1
    `, likePattern(query)).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := s.db.QueryContext(ctx, publicFileQuery+`
        AND f.filename ILIKE $1
        ORDER BY pf.created_at DESC, pf.id
        LIMIT $2 OFFSET $3`, likePattern(query), limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := []models.PublicFile{}
	for rows.Next() {
		var p models.PublicFile
		if err := rows.Scan(&p.ShareID, &p.Filename, &p.MimeType, &p.Size, &p.OwnerName, &p.DownloadCount, &p.SharedAt); err != nil {
			return nil, 0, err
		}
		out = append(out, p)
	}
	return out, total, rows.Err()
}

func (s *Store) PublicByShareID(ctx context.Context, shareID string) (*models.PublicFile, error) {
	var p models.PublicFile
	err := s.db.QueryRowContext(ctx, publicFileQuery+` AND pf.id = $1`, shareID).
		Scan(&p.ShareID, &p.Filename, &p.MimeType, &p.Size, &p.OwnerName, &p.DownloadCount, &p.SharedAt)
	if err != nil {
		return nil, translate(err)
	}
	return &p, nil
}

// TakePublicDownload counts one download of a public file and returns what is
// needed to send it. Counting and reading happen in one statement, so the
// count cannot go up for a share that does not exist or is no longer public.
func (s *Store) TakePublicDownload(ctx context.Context, shareID string) (models.Blob, error) {
	var b models.Blob
	err := s.db.QueryRowContext(ctx, `
        UPDATE public_files pf
        SET download_count = pf.download_count + 1
        FROM files f JOIN file_blobs b ON b.id = f.blob_id
        WHERE pf.id = $1 AND pf.file_id = f.id AND f.visibility = 'public'
        RETURNING f.filename, f.mime_type, b.hash
    `, shareID).Scan(&b.Filename, &b.MimeType, &b.Hash)
	return b, translate(err)
}

// PublicBlob returns the blob behind a public file without counting a download.
func (s *Store) PublicBlob(ctx context.Context, shareID string) (models.Blob, error) {
	var b models.Blob
	err := s.db.QueryRowContext(ctx, `
        SELECT f.filename, f.mime_type, b.hash
        FROM public_files pf
        JOIN files f      ON f.id = pf.file_id
        JOIN file_blobs b ON b.id = f.blob_id
        WHERE pf.id = $1 AND f.visibility = 'public'
    `, shareID).Scan(&b.Filename, &b.MimeType, &b.Hash)
	return b, translate(err)
}
