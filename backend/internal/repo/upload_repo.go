package repo

import "database/sql"

type UploadRepo struct {
	DB *sql.DB
}

func NewUploadRepo(db *sql.DB) *UploadRepo {
	return &UploadRepo{DB: db}
}

// SaveUpload records one uploaded file for a user.
//
// The blob insert is a single "upsert" statement instead of "SELECT, then
// INSERT or UPDATE". With check-then-insert, two people uploading the same new
// file at the same moment both see "not found" and both try to insert; one
// fails on the unique hash. ON CONFLICT lets Postgres settle that race: the
// second upload just bumps ref_count.
//
// isNew tells the caller whether this content was seen for the first time,
// i.e. whether the bytes need to be kept on disk.
func (r *UploadRepo) SaveUpload(userID, hash string, size int64, filename, mimeType string,
	keepBytes func(isNew bool) error) (isNew bool, err error) {

	tx, err := r.DB.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	var blobID string
	// xmax = 0 is true only for a row this statement freshly inserted.
	err = tx.QueryRow(`
        INSERT INTO file_blobs (hash, storage_path, size, ref_count)
        VALUES ($1, $1, $2, 1)
        ON CONFLICT (hash) DO UPDATE SET ref_count = file_blobs.ref_count + 1
        RETURNING id, (xmax = 0)
    `, hash, size).Scan(&blobID, &isNew)
	if err != nil {
		return false, err
	}

	if _, err = tx.Exec(`
        INSERT INTO files (user_id, blob_id, filename, mime_type, size)
        VALUES ($1, $2, $3, $4, $5)
    `, userID, blobID, filename, mimeType, size); err != nil {
		return false, err
	}

	// Put the bytes in place before committing: if that fails we roll back
	// and the database never points at a file that is not on disk.
	if err = keepBytes(isNew); err != nil {
		return false, err
	}
	return isNew, tx.Commit()
}
