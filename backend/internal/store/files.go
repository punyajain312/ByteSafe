package store

import (
	"context"
	"database/sql"
	"strconv"

	"github.com/punyajain312/bytesafe/backend/internal/apperr"
	"github.com/punyajain312/bytesafe/backend/internal/models"

	"github.com/lib/pq"
)

// kindExpr groups MIME types into the few kinds the UI filters and charts by.
// It only looks at f.mime_type, so it works in any query that aliases files as f.
const kindExpr = `CASE
    WHEN f.mime_type LIKE 'image/%' THEN 'image'
    WHEN f.mime_type LIKE 'video/%' THEN 'video'
    WHEN f.mime_type LIKE 'audio/%' THEN 'audio'
    WHEN f.mime_type IN ('application/zip', 'application/gzip', 'application/x-tar',
                         'application/x-7z-compressed', 'application/vnd.rar',
                         'application/x-rar-compressed', 'application/x-bzip2') THEN 'archive'
    WHEN f.mime_type LIKE 'text/%' OR f.mime_type LIKE 'application/vnd.%'
      OR f.mime_type IN ('application/pdf', 'application/msword', 'application/json',
                         'application/rtf', 'application/xml') THEN 'document'
    ELSE 'other' END`

// Sort keys are mapped to fixed SQL here; user input is never put into ORDER BY.
var fileSortColumns = map[string]string{
	"name": "LOWER(f.filename)",
	"size": "f.size",
	"date": "f.created_at",
}

// ListFiles returns one page of the caller's files plus the total that match.
func (s *Store) ListFiles(ctx context.Context, userID string, flt models.FileFilter) ([]models.File, int, error) {
	where := "f.user_id = $1"
	args := []any{userID}
	// add appends "AND <cond> $n" with the value bound as parameter n.
	add := func(cond string, v any) {
		args = append(args, v)
		where += " AND " + cond + " $" + strconv.Itoa(len(args))
	}
	if flt.Query != "" {
		add("f.filename ILIKE", likePattern(flt.Query))
	}
	if flt.Visibility != "" {
		add("f.visibility =", flt.Visibility)
	}
	if flt.Kind != "" {
		add("("+kindExpr+") =", flt.Kind)
	}
	if flt.OwnedOnly {
		where += " AND f.visibility <> 'shared'"
	}

	order, ok := fileSortColumns[flt.Sort]
	if !ok {
		order, flt.Desc = "f.created_at", true
	}
	if flt.Desc {
		order += " DESC"
	}

	args = append(args, flt.Limit, flt.Offset)
	// COUNT(*) OVER() returns the total number of matching rows alongside the
	// page, so the list and its total come from one consistent query.
	rows, err := s.db.QueryContext(ctx, `
        SELECT f.id, f.filename, f.mime_type, f.size, f.visibility, f.created_at,
               pf.id, COALESCE(pf.download_count, 0),
               sharer.name,
               (SELECT COUNT(*) FROM file_shares fs WHERE fs.file_id = f.id),
               COUNT(*) OVER()
        FROM files f
        LEFT JOIN public_files pf ON pf.file_id = f.id
        LEFT JOIN files origin    ON origin.id = f.shared_from
        LEFT JOIN users sharer    ON sharer.id = origin.user_id
        WHERE `+where+`
        ORDER BY `+order+`, f.id
        LIMIT $`+strconv.Itoa(len(args)-1)+` OFFSET $`+strconv.Itoa(len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	files, total := []models.File{}, 0
	for rows.Next() {
		var f models.File
		if err := rows.Scan(&f.ID, &f.Filename, &f.MimeType, &f.Size, &f.Visibility, &f.CreatedAt,
			&f.ShareID, &f.DownloadCount, &f.SharedBy, &f.SharedWithCount, &total); err != nil {
			return nil, 0, err
		}
		files = append(files, f)
	}
	return files, total, rows.Err()
}

// SaveUpload records one uploaded file for a user and returns the new file id.
//
// The blob insert is a single "upsert" statement instead of "SELECT, then
// INSERT or UPDATE". With check-then-insert, two people uploading the same new
// file at the same moment both see "not found" and both try to insert; one
// fails on the unique hash. ON CONFLICT lets Postgres settle that race: the
// second upload waits for the first, then just bumps ref_count.
//
// keepBytes is called with isNew = true when this content was seen for the
// first time, i.e. when the bytes must be kept on disk.
func (s *Store) SaveUpload(ctx context.Context, userID, hash string, size int64, filename, mimeType string,
	keepBytes func(isNew bool) error) (fileID string, isNew bool, err error) {

	err = s.inTx(ctx, func(tx *sql.Tx) error {
		var blobID string
		// xmax = 0 is true only for a row this statement freshly inserted.
		if err := tx.QueryRowContext(ctx, `
            INSERT INTO file_blobs (hash, storage_path, size, ref_count)
            VALUES ($1, $1, $2, 1)
            ON CONFLICT (hash) DO UPDATE SET ref_count = file_blobs.ref_count + 1
            RETURNING id, (xmax = 0)
        `, hash, size).Scan(&blobID, &isNew); err != nil {
			return err
		}

		if err := tx.QueryRowContext(ctx, `
            INSERT INTO files (user_id, blob_id, filename, mime_type, size)
            VALUES ($1, $2, $3, $4, $5) RETURNING id
        `, userID, blobID, filename, mimeType, size).Scan(&fileID); err != nil {
			return err
		}

		// Put the bytes in place before committing: if that fails we roll
		// back and the database never points at a file that is not on disk.
		return keepBytes(isNew)
	})
	return fileID, isNew, err
}

// OwnedBlob returns what is needed to send a file the caller owns.
func (s *Store) OwnedBlob(ctx context.Context, userID, fileID string) (models.Blob, error) {
	var b models.Blob
	err := s.db.QueryRowContext(ctx, `
        SELECT f.filename, f.mime_type, b.hash
        FROM files f JOIN file_blobs b ON b.id = f.blob_id
        WHERE f.id = $1 AND f.user_id = $2
    `, fileID, userID).Scan(&b.Filename, &b.MimeType, &b.Hash)
	return b, translate(err)
}

func (s *Store) RenameFile(ctx context.Context, userID, fileID, filename string) error {
	res, err := s.db.ExecContext(ctx, `
        UPDATE files SET filename = $3 WHERE id = $1 AND user_id = $2
    `, fileID, userID, filename)
	if err != nil {
		return translate(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return apperr.NotFound
	}
	return nil
}

// DeleteFile removes a file the caller owns. See deleteFileTx.
func (s *Store) DeleteFile(ctx context.Context, userID, fileID string) (unusedHash string, err error) {
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		unusedHash, err = deleteFileTx(ctx, tx, fileID, &userID)
		return err
	})
	return unusedHash, err
}

// deleteFileTx deletes one file and everything that hangs off it, then gives
// back the blob references that were held.
//
// Deleting a file a person owns also removes the copies they shared with
// other people: access ends for everyone at the same moment. Its public link
// and share records go too (the database cascades those). Deleting a copy
// that was shared with you removes only your copy.
//
// If the last reference to the blob is gone, the blob row is deleted and its
// hash returned, so the caller can remove the bytes after the commit.
// ownerID nil means "any owner" and is used only by admin moderation.
func deleteFileTx(ctx context.Context, tx *sql.Tx, fileID string, ownerID *string) (unusedHash string, err error) {
	// Lock the file first. This both checks ownership and stops a share from
	// being created while the file is on its way out.
	var blobID string
	err = tx.QueryRowContext(ctx, `
        SELECT blob_id FROM files
        WHERE id = $1 AND ($2::uuid IS NULL OR user_id = $2::uuid)
        FOR UPDATE
    `, fileID, ownerID).Scan(&blobID)
	if err != nil {
		return "", translate(err)
	}

	// Copies point at the original through shared_from, and always at the
	// same blob. They must go before the original does: deleting the original
	// first would clear shared_from and leave them unfindable.
	res, err := tx.ExecContext(ctx, `DELETE FROM files WHERE shared_from = $1`, fileID)
	if err != nil {
		return "", err
	}
	copies, _ := res.RowsAffected()
	if _, err := tx.ExecContext(ctx, `DELETE FROM files WHERE id = $1`, fileID); err != nil {
		return "", err
	}

	// The UPDATE takes a row lock on the blob, so two concurrent deletes of
	// the last two references cannot both read ref_count = 1.
	var refCount int
	var hash string
	if err := tx.QueryRowContext(ctx, `
        UPDATE file_blobs SET ref_count = ref_count - $2
        WHERE id = $1 RETURNING ref_count, hash
    `, blobID, copies+1).Scan(&refCount, &hash); err != nil {
		return "", err
	}
	if refCount > 0 {
		return "", nil
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM file_blobs WHERE id = $1`, blobID); err != nil {
		return "", err
	}
	return hash, nil
}

// SetVisibility makes files the caller owns public or private and keeps the
// public_files table in step, in one transaction:
//
//	public  -> the file gets a row in public_files (its public link)
//	private -> that row is removed
//
// Every statement filters on user_id, so ids that belong to other users are
// simply not matched. Copies shared with the caller are skipped: only the
// original owner can publish a file. It returns how many files were changed.
func (s *Store) SetVisibility(ctx context.Context, userID string, fileIDs []string, public bool) (changed int64, err error) {
	ids := pq.Array(fileIDs)
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		visibility := models.VisibilityPrivate
		if public {
			visibility = models.VisibilityPublic
		}
		res, err := tx.ExecContext(ctx, `
            UPDATE files SET visibility = $1
            WHERE user_id = $2 AND id = ANY($3::uuid[]) AND shared_from IS NULL
              AND visibility <> 'shared'
        `, visibility, userID, ids)
		if err != nil {
			return err
		}
		changed, _ = res.RowsAffected()

		if public {
			_, err = tx.ExecContext(ctx, `
                INSERT INTO public_files (file_id, owner_id)
                SELECT id, user_id FROM files
                WHERE user_id = $1 AND id = ANY($2::uuid[]) AND visibility = 'public'
                ON CONFLICT (file_id) DO NOTHING
            `, userID, ids)
		} else {
			_, err = tx.ExecContext(ctx, `
                DELETE FROM public_files WHERE owner_id = $1 AND file_id = ANY($2::uuid[])
            `, userID, ids)
		}
		return err
	})
	if isPgCode(err, pgInvalidText) {
		return 0, apperr.NotFound
	}
	return changed, err
}

// PublicShareID returns the share id of a file the caller owns and has made public.
func (s *Store) PublicShareID(ctx context.Context, userID, fileID string) (string, error) {
	var id string
	err := s.db.QueryRowContext(ctx, `
        SELECT id FROM public_files WHERE file_id = $1 AND owner_id = $2
    `, fileID, userID).Scan(&id)
	return id, translate(err)
}

// Stats reports what deduplication saves for one user.
func (s *Store) Stats(ctx context.Context, userID string) (models.StorageStats, error) {
	var st models.StorageStats
	err := s.db.QueryRowContext(ctx, `
        SELECT
            (SELECT COUNT(*) FROM files WHERE user_id = $1),
            (SELECT COALESCE(SUM(size), 0) FROM files WHERE user_id = $1),
            (SELECT COALESCE(SUM(size), 0) FROM file_blobs
              WHERE id IN (SELECT blob_id FROM files WHERE user_id = $1)),
            (SELECT COUNT(*) FROM files WHERE user_id = $1 AND visibility = 'public'),
            (SELECT COUNT(*) FROM files WHERE user_id = $1 AND visibility = 'shared')
    `, userID).Scan(&st.FileCount, &st.LogicalBytes, &st.PhysicalBytes, &st.PublicCount, &st.SharedCount)
	st.SavedBytes = st.LogicalBytes - st.PhysicalBytes
	return st, err
}
