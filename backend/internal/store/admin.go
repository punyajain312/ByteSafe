package store

import (
	"context"
	"database/sql"

	"github.com/punyajain312/bytesafe/backend/internal/apperr"
	"github.com/punyajain312/bytesafe/backend/internal/models"
)

var ErrLastAdmin = apperr.New(apperr.KindConflict, "last_admin", "This is the only admin account. Make someone else an admin first.")

func (s *Store) AdminStats(ctx context.Context) (models.AdminStats, error) {
	var st models.AdminStats
	err := s.db.QueryRowContext(ctx, `
        SELECT
            (SELECT COUNT(*) FROM users),
            (SELECT COUNT(*) FROM files),
            (SELECT COUNT(*) FROM file_blobs),
            (SELECT COALESCE(SUM(size), 0) FROM files),
            (SELECT COALESCE(SUM(size), 0) FROM file_blobs),
            (SELECT COUNT(*) FROM public_files),
            (SELECT COALESCE(SUM(download_count), 0) FROM public_files)
    `).Scan(&st.UserCount, &st.FileCount, &st.BlobCount, &st.LogicalBytes, &st.PhysicalBytes,
		&st.PublicCount, &st.TotalDownloads)
	if err != nil {
		return st, err
	}
	st.SavedBytes = st.LogicalBytes - st.PhysicalBytes

	// generate_series produces all 30 days, so days with no uploads still
	// appear with a zero instead of leaving a gap in the chart.
	rows, err := s.db.QueryContext(ctx, `
        SELECT to_char(d.day, 'YYYY-MM-DD'), COUNT(f.id), COALESCE(SUM(f.size), 0)
        FROM generate_series((NOW() AT TIME ZONE 'UTC')::date - 29, (NOW() AT TIME ZONE 'UTC')::date, INTERVAL '1 day') AS d(day)
        LEFT JOIN files f ON (f.created_at AT TIME ZONE 'UTC')::date = d.day::date
        GROUP BY d.day ORDER BY d.day`)
	if err != nil {
		return st, err
	}
	defer rows.Close()
	st.UploadsByDay = []models.DayCount{}
	for rows.Next() {
		var d models.DayCount
		if err := rows.Scan(&d.Day, &d.Count, &d.Bytes); err != nil {
			return st, err
		}
		st.UploadsByDay = append(st.UploadsByDay, d)
	}
	if err := rows.Err(); err != nil {
		return st, err
	}

	kinds, err := s.db.QueryContext(ctx, `
        SELECT `+kindExpr+` AS kind, COUNT(*), COALESCE(SUM(f.size), 0)
        FROM files f GROUP BY kind ORDER BY COUNT(*) DESC`)
	if err != nil {
		return st, err
	}
	defer kinds.Close()
	st.ByKind = []models.KindCount{}
	for kinds.Next() {
		var k models.KindCount
		if err := kinds.Scan(&k.Kind, &k.Count, &k.Bytes); err != nil {
			return st, err
		}
		st.ByKind = append(st.ByKind, k)
	}
	if err := kinds.Err(); err != nil {
		return st, err
	}

	top, err := s.db.QueryContext(ctx, `
        SELECT u.id, u.name, u.email, u.role, u.created_at, COUNT(f.id), COALESCE(SUM(f.size), 0) AS bytes
        FROM users u JOIN files f ON f.user_id = u.id
        GROUP BY u.id ORDER BY bytes DESC, u.id LIMIT 5`)
	if err != nil {
		return st, err
	}
	defer top.Close()
	st.TopUsers = []models.AdminUser{}
	for top.Next() {
		var u models.AdminUser
		if err := top.Scan(&u.ID, &u.Name, &u.Email, &u.Role, &u.CreatedAt, &u.FileCount, &u.StorageBytes); err != nil {
			return st, err
		}
		st.TopUsers = append(st.TopUsers, u)
	}
	if err := top.Err(); err != nil {
		return st, err
	}

	st.RecentFiles, _, err = s.AdminListFiles(ctx, "", 8, 0)
	return st, err
}

func (s *Store) AdminListUsers(ctx context.Context, query string, limit, offset int) ([]models.AdminUser, int, error) {
	rows, err := s.db.QueryContext(ctx, `
        SELECT u.id, u.name, u.email, u.role, u.created_at,
               COUNT(f.id), COALESCE(SUM(f.size), 0), COUNT(*) OVER()
        FROM users u
        LEFT JOIN files f ON f.user_id = u.id
        WHERE u.name ILIKE $1 OR u.email ILIKE $1
        GROUP BY u.id
        ORDER BY u.created_at DESC, u.id
        LIMIT $2 OFFSET $3
    `, likePattern(query), limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	users, total := []models.AdminUser{}, 0
	for rows.Next() {
		var u models.AdminUser
		if err := rows.Scan(&u.ID, &u.Name, &u.Email, &u.Role, &u.CreatedAt, &u.FileCount, &u.StorageBytes, &total); err != nil {
			return nil, 0, err
		}
		users = append(users, u)
	}
	return users, total, rows.Err()
}

// SetUserRole changes a user's role, refusing to demote the last admin.
func (s *Store) SetUserRole(ctx context.Context, userID, role string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := guardLastAdmin(ctx, tx, userID, role == models.RoleAdmin); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE users SET role = $2 WHERE id = $1`, userID, role)
		return err
	})
}

// guardLastAdmin locks every admin row, then fails if the change would leave
// no admin. Locking first means two admins demoting each other at the same
// moment cannot both pass the check.
func guardLastAdmin(ctx context.Context, tx *sql.Tx, userID string, staysAdmin bool) error {
	rows, err := tx.QueryContext(ctx, `SELECT id FROM users WHERE role = 'admin' ORDER BY id FOR UPDATE`)
	if err != nil {
		return err
	}
	defer rows.Close()
	admins, targetIsAdmin := 0, false
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		admins++
		targetIsAdmin = targetIsAdmin || id == userID
	}
	if err := rows.Err(); err != nil {
		return err
	}

	var exists bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE id = $1)`, userID).Scan(&exists); err != nil {
		return translate(err)
	}
	if !exists {
		return apperr.NotFound
	}
	if targetIsAdmin && !staysAdmin && admins == 1 {
		return ErrLastAdmin
	}
	return nil
}

// DeleteUser removes a user and everything they uploaded. It returns the
// hashes of blobs nobody references any more, so the caller can delete the
// bytes from disk after the transaction commits.
func (s *Store) DeleteUser(ctx context.Context, userID string) (unusedHashes []string, err error) {
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		if err := guardLastAdmin(ctx, tx, userID, false); err != nil {
			return err
		}

		// Copies of this user's files that were shared with other people go
		// with the account, the same as when a single file is deleted.
		if _, err := tx.ExecContext(ctx, `
            WITH removed AS (
                DELETE FROM files
                WHERE shared_from IN (SELECT id FROM files WHERE user_id = $1)
                RETURNING blob_id
            )
            UPDATE file_blobs b SET ref_count = b.ref_count - held.n
            FROM (SELECT blob_id, COUNT(*) AS n FROM removed GROUP BY blob_id) held
            WHERE b.id = held.blob_id
        `, userID); err != nil {
			return err
		}

		// Give back every blob reference this user's files hold. Deleting the
		// user cascades to their files, but a cascade knows nothing about
		// ref_count, so that has to be done here first.
		if _, err := tx.ExecContext(ctx, `
            UPDATE file_blobs b SET ref_count = b.ref_count - held.n
            FROM (SELECT blob_id, COUNT(*) AS n FROM files WHERE user_id = $1 GROUP BY blob_id) held
            WHERE b.id = held.blob_id
        `, userID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM file_shares WHERE shared_with_email = (SELECT email FROM users WHERE id = $1)`, userID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM users WHERE id = $1`, userID); err != nil {
			return err
		}

		rows, err := tx.QueryContext(ctx, `DELETE FROM file_blobs WHERE ref_count <= 0 RETURNING hash`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var h string
			if err := rows.Scan(&h); err != nil {
				return err
			}
			unusedHashes = append(unusedHashes, h)
		}
		return rows.Err()
	})
	return unusedHashes, err
}

func (s *Store) AdminListFiles(ctx context.Context, query string, limit, offset int) ([]models.AdminFile, int, error) {
	rows, err := s.db.QueryContext(ctx, `
        SELECT f.id, f.filename, f.mime_type, f.size, f.visibility, u.id, u.email,
               COALESCE(pf.download_count, 0), f.created_at, COUNT(*) OVER()
        FROM files f
        JOIN users u ON u.id = f.user_id
        LEFT JOIN public_files pf ON pf.file_id = f.id
        WHERE f.filename ILIKE $1 OR u.email ILIKE $1
        ORDER BY f.created_at DESC, f.id
        LIMIT $2 OFFSET $3
    `, likePattern(query), limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	files, total := []models.AdminFile{}, 0
	for rows.Next() {
		var f models.AdminFile
		if err := rows.Scan(&f.ID, &f.Filename, &f.MimeType, &f.Size, &f.Visibility, &f.OwnerID, &f.OwnerEmail,
			&f.DownloadCount, &f.CreatedAt, &total); err != nil {
			return nil, 0, err
		}
		files = append(files, f)
	}
	return files, total, rows.Err()
}

// AdminDeleteFile removes any user's file (moderation).
func (s *Store) AdminDeleteFile(ctx context.Context, fileID string) (unusedHash string, err error) {
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		unusedHash, err = deleteFileTx(ctx, tx, fileID, nil)
		return err
	})
	return unusedHash, err
}

// AdminUnpublish takes down a public file without deleting it.
func (s *Store) AdminUnpublish(ctx context.Context, fileID string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE files SET visibility = 'private' WHERE id = $1 AND visibility = 'public'`, fileID)
		if err != nil {
			return translate(err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return apperr.NotFound
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM public_files WHERE file_id = $1`, fileID)
		return err
	})
}
