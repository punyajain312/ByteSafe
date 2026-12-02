package repo

import (
	"database/sql"

	"balkanid-capstone/internal/models"
)

// ShareRepo reads the public side of sharing: files anyone can list and download.
// Making a file public or private is done by FileRepo.SetVisibility.
type ShareRepo struct {
	DB *sql.DB
}

func NewShareRepo(db *sql.DB) *ShareRepo {
	return &ShareRepo{DB: db}
}

func (r *ShareRepo) ListShares() ([]models.PublicFile, error) {
	rows, err := r.DB.Query(`
        SELECT pf.id, pf.file_id, pf.owner_id, u.name,
               f.filename, f.mime_type, f.size,
               pf.download_count, pf.created_at
        FROM public_files pf
        JOIN files f ON pf.file_id = f.id
        JOIN users u ON pf.owner_id = u.id
        WHERE f.visibility = 'public'
        ORDER BY pf.created_at DESC
    `)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	shares := []models.PublicFile{}
	for rows.Next() {
		var pf models.PublicFile
		if err := rows.Scan(&pf.ID, &pf.FileID, &pf.OwnerID, &pf.OwnerName,
			&pf.Filename, &pf.MimeType, &pf.Size, &pf.DownloadCount, &pf.CreatedAt); err != nil {
			return nil, err
		}
		shares = append(shares, pf)
	}
	return shares, rows.Err()
}

func (r *ShareRepo) GetShareByID(id string) (*models.PublicFile, error) {
	var pf models.PublicFile
	err := r.DB.QueryRow(`
        SELECT pf.id, pf.file_id, pf.owner_id, u.name,
               f.filename, f.mime_type, f.size,
               pf.download_count, pf.created_at
        FROM public_files pf
        JOIN files f ON pf.file_id = f.id
        JOIN users u ON pf.owner_id = u.id
        WHERE pf.id = $1 AND f.visibility = 'public'
    `, id).Scan(&pf.ID, &pf.FileID, &pf.OwnerID, &pf.OwnerName,
		&pf.Filename, &pf.MimeType, &pf.Size, &pf.DownloadCount, &pf.CreatedAt)
	if err != nil {
		return nil, notFoundIfNoRows(err)
	}
	return &pf, nil
}

// TakeDownload counts one download of a public share and returns what is
// needed to send the file. Counting and reading happen in one statement, so
// the count cannot go up for a share that does not exist or is no longer public.
func (r *ShareRepo) TakeDownload(shareID string) (models.Download, error) {
	var d models.Download
	err := r.DB.QueryRow(`
        UPDATE public_files pf
        SET download_count = pf.download_count + 1
        FROM files f
        JOIN file_blobs b ON f.blob_id = b.id
        WHERE pf.id = $1 AND pf.file_id = f.id AND f.visibility = 'public'
        RETURNING f.filename, f.mime_type, b.hash
    `, shareID).Scan(&d.Filename, &d.MimeType, &d.Hash)
	return d, notFoundIfNoRows(err)
}
