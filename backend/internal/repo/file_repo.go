package repo

import (
	"database/sql"
	"errors"

	"balkanid-capstone/internal/models"

	"github.com/lib/pq"
)

var ErrInvalidInput = errors.New("invalid input")

type FileRepo struct {
	DB *sql.DB
}

func NewFileRepo(db *sql.DB) *FileRepo {
	return &FileRepo{DB: db}
}

func (r *FileRepo) ListFiles(userID string) ([]models.File, error) {
	rows, err := r.DB.Query(`
        SELECT f.id, f.filename, f.mime_type, f.size, f.created_at,
               b.hash, b.ref_count, f.visibility
        FROM files f
        JOIN file_blobs b ON f.blob_id = b.id
        WHERE f.user_id = $1
        ORDER BY f.created_at DESC
    `, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	files := []models.File{}
	for rows.Next() {
		var f models.File
		if err := rows.Scan(&f.ID, &f.Filename, &f.MimeType, &f.Size, &f.CreatedAt,
			&f.Hash, &f.RefCount, &f.Visibility); err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	return files, rows.Err()
}

// SetVisibility changes the visibility of files the caller owns and keeps the
// public_files table in step with it, all in one transaction:
//
//	public  -> the file gets a row in public_files (its public share link)
//	private -> that row is removed
//
// Every statement filters on user_id, so ids belonging to other users are
// simply not matched. It returns how many files were actually changed.
func (r *FileRepo) SetVisibility(userID string, fileIDs []string, visibility string) (int64, error) {
	if visibility != "public" && visibility != "private" {
		return 0, ErrInvalidInput
	}

	tx, err := r.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	ids := pq.Array(fileIDs)
	res, err := tx.Exec(`
        UPDATE files SET visibility = $1
        WHERE user_id = $2 AND id = ANY($3::uuid[])
    `, visibility, userID, ids)
	if err != nil {
		return 0, invalidIfBadUUID(err)
	}
	changed, _ := res.RowsAffected()

	if visibility == "public" {
		_, err = tx.Exec(`
            INSERT INTO public_files (file_id, owner_id)
            SELECT id, user_id FROM files
            WHERE user_id = $1 AND id = ANY($2::uuid[])
            ON CONFLICT (file_id) DO NOTHING
        `, userID, ids)
	} else {
		_, err = tx.Exec(`
            DELETE FROM public_files
            WHERE owner_id = $1 AND file_id = ANY($2::uuid[])
        `, userID, ids)
	}
	if err != nil {
		return 0, err
	}
	return changed, tx.Commit()
}

// GetPublicShareID returns the share id of a file the caller owns and has made public.
func (r *FileRepo) GetPublicShareID(userID, fileID string) (string, error) {
	var id string
	err := r.DB.QueryRow(`
        SELECT id FROM public_files WHERE file_id = $1 AND owner_id = $2
    `, fileID, userID).Scan(&id)
	return id, notFoundIfNoRows(err)
}

// GetOwnedBlob returns what is needed to send a file the caller owns.
func (r *FileRepo) GetOwnedBlob(userID, fileID string) (models.Download, error) {
	var d models.Download
	err := r.DB.QueryRow(`
        SELECT f.filename, f.mime_type, b.hash
        FROM files f
        JOIN file_blobs b ON f.blob_id = b.id
        WHERE f.id = $1 AND f.user_id = $2
    `, fileID, userID).Scan(&d.Filename, &d.MimeType, &d.Hash)
	return d, notFoundIfNoRows(err)
}

// DeleteFile removes the caller's file row and drops one reference from its
// blob. It reports the blob hash and whether the blob itself is now unused, so
// the caller can delete the bytes from storage after the transaction commits.
func (r *FileRepo) DeleteFile(userID, fileID string) (hash string, blobUnused bool, err error) {
	tx, err := r.DB.Begin()
	if err != nil {
		return "", false, err
	}
	defer tx.Rollback()

	var blobID string
	err = tx.QueryRow(`
        DELETE FROM files WHERE id = $1 AND user_id = $2 RETURNING blob_id
    `, fileID, userID).Scan(&blobID)
	if err != nil {
		return "", false, notFoundIfNoRows(err)
	}

	// The UPDATE takes a row lock on the blob, so two concurrent deletes of
	// the last two references cannot both read ref_count = 1.
	var refCount int
	err = tx.QueryRow(`
        UPDATE file_blobs SET ref_count = ref_count - 1
        WHERE id = $1 RETURNING ref_count, hash
    `, blobID).Scan(&refCount, &hash)
	if err != nil {
		return "", false, err
	}

	if refCount <= 0 {
		if _, err := tx.Exec(`DELETE FROM file_blobs WHERE id = $1`, blobID); err != nil {
			return "", false, err
		}
		blobUnused = true
	}
	return hash, blobUnused, tx.Commit()
}

func notFoundIfNoRows(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return invalidIfBadUUID(err)
}

// A malformed id (not a UUID) is the caller's mistake, not a server error.
// 22P02 = invalid_text_representation.
func invalidIfBadUUID(err error) error {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == "22P02" {
		return ErrInvalidInput
	}
	return err
}
