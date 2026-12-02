package repo

import (
	"database/sql"
	"errors"

	"balkanid-capstone/internal/models"
)

var ErrRecipientNotFound = errors.New("no user with that email")

// PartialPublicRepo handles sharing a file with one specific user.
//
// Sharing gives the recipient their own row in "files" that points at the same
// blob, so the bytes are stored once and the blob's ref_count goes up by one.
type PartialPublicRepo struct {
	db *sql.DB
}

func NewPartialPublicRepo(db *sql.DB) *PartialPublicRepo {
	return &PartialPublicRepo{db: db}
}

func (r *PartialPublicRepo) Share(ownerID, fileID, email string) error {
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// The file must belong to the caller. FOR UPDATE keeps it from being
	// deleted while we are creating a copy that points at its blob.
	var blobID, filename, mimeType string
	var size int64
	err = tx.QueryRow(`
        SELECT blob_id, filename, mime_type, size FROM files
        WHERE id = $1 AND user_id = $2
        FOR UPDATE
    `, fileID, ownerID).Scan(&blobID, &filename, &mimeType, &size)
	if err != nil {
		return notFoundIfNoRows(err)
	}

	var recipientID string
	err = tx.QueryRow(`SELECT id FROM users WHERE email = $1`, email).Scan(&recipientID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrRecipientNotFound
	}
	if err != nil {
		return err
	}
	if recipientID == ownerID {
		return ErrInvalidInput
	}

	// Sharing the same file with the same person twice is a no-op.
	res, err := tx.Exec(`
        INSERT INTO file_shares (file_id, shared_with_email) VALUES ($1, $2)
        ON CONFLICT (file_id, shared_with_email) DO NOTHING
    `, fileID, email)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return tx.Commit()
	}

	if _, err = tx.Exec(`
        INSERT INTO files (user_id, blob_id, filename, visibility, mime_type, size, shared_from)
        VALUES ($1, $2, $3, 'shared', $4, $5, $6)
    `, recipientID, blobID, filename, mimeType, size, fileID); err != nil {
		return err
	}
	if _, err = tx.Exec(`UPDATE file_blobs SET ref_count = ref_count + 1 WHERE id = $1`, blobID); err != nil {
		return err
	}
	return tx.Commit()
}

// Unshare revokes a share: it removes the share record and the recipient's copy.
func (r *PartialPublicRepo) Unshare(ownerID, fileID, email string) error {
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var owned bool
	if err := tx.QueryRow(`
        SELECT EXISTS (SELECT 1 FROM files WHERE id = $1 AND user_id = $2)
    `, fileID, ownerID).Scan(&owned); err != nil {
		return invalidIfBadUUID(err)
	}
	if !owned {
		return ErrNotFound
	}

	if _, err := tx.Exec(`
        DELETE FROM file_shares WHERE file_id = $1 AND shared_with_email = $2
    `, fileID, email); err != nil {
		return err
	}

	// Remove the recipient's copy, if they have not already deleted it, and
	// give back the blob reference it held. The owner still holds one, so the
	// count cannot reach zero here.
	_, err = tx.Exec(`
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
	if err != nil {
		return err
	}
	return tx.Commit()
}

// ListForFile returns who a file is shared with. Only the owner may ask.
func (r *PartialPublicRepo) ListForFile(ownerID, fileID string) ([]models.PartialPublic, error) {
	rows, err := r.db.Query(`
        SELECT s.id, s.file_id, s.shared_with_email, s.created_at
        FROM file_shares s
        JOIN files f ON f.id = s.file_id
        WHERE s.file_id = $1 AND f.user_id = $2
        ORDER BY s.created_at
    `, fileID, ownerID)
	if err != nil {
		return nil, invalidIfBadUUID(err)
	}
	return scanShares(rows)
}

// ListForEmail returns the shares addressed to one email.
func (r *PartialPublicRepo) ListForEmail(email string) ([]models.PartialPublic, error) {
	rows, err := r.db.Query(`
        SELECT id, file_id, shared_with_email, created_at
        FROM file_shares WHERE shared_with_email = $1
        ORDER BY created_at
    `, email)
	if err != nil {
		return nil, err
	}
	return scanShares(rows)
}

func scanShares(rows *sql.Rows) ([]models.PartialPublic, error) {
	defer rows.Close()
	shares := []models.PartialPublic{}
	for rows.Next() {
		var s models.PartialPublic
		if err := rows.Scan(&s.ID, &s.FileID, &s.SharedWithEmail, &s.CreatedAt); err != nil {
			return nil, err
		}
		shares = append(shares, s)
	}
	return shares, rows.Err()
}
