package store

import (
	"context"
	"time"

	"github.com/punyajain312/bytesafe/backend/internal/apperr"
	"github.com/punyajain312/bytesafe/backend/internal/models"
)

var ErrEmailTaken = apperr.New(apperr.KindConflict, "email_taken", "An account with this email already exists")

const userColumns = `id, name, email, role, created_at, password_hash`

func scanUser(row interface{ Scan(...any) error }) (*models.User, error) {
	var u models.User
	if err := row.Scan(&u.ID, &u.Name, &u.Email, &u.Role, &u.CreatedAt, &u.PasswordHash); err != nil {
		return nil, translate(err)
	}
	return &u, nil
}

func (s *Store) CreateUser(ctx context.Context, name, email, passwordHash string) (*models.User, error) {
	u, err := scanUser(s.db.QueryRowContext(ctx, `
        INSERT INTO users (name, email, password_hash, role)
        VALUES ($1, $2, $3, 'user')
        RETURNING `+userColumns, name, email, passwordHash))
	if isPgCode(err, pgUniqueViolation) {
		return nil, ErrEmailTaken
	}
	return u, err
}

func (s *Store) UserByEmail(ctx context.Context, email string) (*models.User, error) {
	return scanUser(s.db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE email = $1`, email))
}

func (s *Store) UserByID(ctx context.Context, id string) (*models.User, error) {
	return scanUser(s.db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE id = $1`, id))
}

func (s *Store) UpdateUserName(ctx context.Context, id, name string) (*models.User, error) {
	return scanUser(s.db.QueryRowContext(ctx, `
        UPDATE users SET name = $2 WHERE id = $1 RETURNING `+userColumns, id, name))
}

func (s *Store) UpdatePassword(ctx context.Context, id, passwordHash string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE users SET password_hash = $2 WHERE id = $1`, id, passwordHash)
	return err
}

// UpsertAdmin creates the admin account or resets its password and role.
func (s *Store) UpsertAdmin(ctx context.Context, email, passwordHash string) error {
	_, err := s.db.ExecContext(ctx, `
        INSERT INTO users (name, email, password_hash, role)
        VALUES ('Admin', $1, $2, 'admin')
        ON CONFLICT (email) DO UPDATE
        SET password_hash = EXCLUDED.password_hash, role = 'admin'
    `, email, passwordHash)
	return err
}

// ---- refresh tokens ----

type RefreshToken struct {
	ID        string
	UserID    string
	FamilyID  string
	ExpiresAt time.Time
	UsedAt    *time.Time // exchanged for a new token (rotation)
	RevokedAt *time.Time // ended on purpose (logout, password change, theft)
}

// CreateRefreshToken stores a new token. An empty familyID starts a new family
// (a fresh login); otherwise the token joins the family it was rotated from.
func (s *Store) CreateRefreshToken(ctx context.Context, userID, familyID, tokenHash, userAgent string, expiresAt time.Time) error {
	_, err := s.db.ExecContext(ctx, `
        INSERT INTO refresh_tokens (user_id, family_id, token_hash, user_agent, expires_at)
        VALUES ($1, COALESCE(NULLIF($2, '')::uuid, gen_random_uuid()), $3, $4, $5)
    `, userID, familyID, tokenHash, userAgent, expiresAt)
	return err
}

// UseRefreshToken marks a token as used and returns it as it was before.
//
// The UPDATE only matches a token that is still live, and Postgres locks the
// row while it runs. If two requests present the same token at the same
// moment, exactly one of them gets used = true.
func (s *Store) UseRefreshToken(ctx context.Context, tokenHash string) (rt RefreshToken, used bool, err error) {
	err = s.db.QueryRowContext(ctx, `
        UPDATE refresh_tokens SET used_at = NOW()
        WHERE token_hash = $1 AND used_at IS NULL AND revoked_at IS NULL AND expires_at > NOW()
        RETURNING id, user_id, family_id, expires_at
    `, tokenHash).Scan(&rt.ID, &rt.UserID, &rt.FamilyID, &rt.ExpiresAt)
	if err == nil {
		return rt, true, nil
	}

	// Not live. Find out why: unknown, expired, revoked, or already used.
	err = s.db.QueryRowContext(ctx, `
        SELECT id, user_id, family_id, expires_at, used_at, revoked_at
        FROM refresh_tokens WHERE token_hash = $1
    `, tokenHash).Scan(&rt.ID, &rt.UserID, &rt.FamilyID, &rt.ExpiresAt, &rt.UsedAt, &rt.RevokedAt)
	return rt, false, translate(err)
}

func (s *Store) RevokeRefreshToken(ctx context.Context, tokenHash string) error {
	_, err := s.db.ExecContext(ctx, `
        UPDATE refresh_tokens SET revoked_at = NOW()
        WHERE token_hash = $1 AND revoked_at IS NULL`, tokenHash)
	return err
}

func (s *Store) RevokeTokenFamily(ctx context.Context, familyID string) error {
	_, err := s.db.ExecContext(ctx, `
        UPDATE refresh_tokens SET revoked_at = NOW()
        WHERE family_id = $1 AND revoked_at IS NULL`, familyID)
	return err
}

func (s *Store) RevokeAllUserTokens(ctx context.Context, userID string) error {
	_, err := s.db.ExecContext(ctx, `
        UPDATE refresh_tokens SET revoked_at = NOW()
        WHERE user_id = $1 AND revoked_at IS NULL`, userID)
	return err
}

// DeleteStaleRefreshTokens removes tokens that expired more than a day ago.
func (s *Store) DeleteStaleRefreshTokens(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM refresh_tokens WHERE expires_at < NOW() - INTERVAL '1 day'`)
	return err
}
