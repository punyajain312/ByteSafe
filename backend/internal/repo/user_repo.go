package repo

import (
	"database/sql"
	"errors"

	"balkanid-capstone/internal/models"

	"github.com/lib/pq"
)

var (
	ErrEmailTaken = errors.New("email already registered")
	ErrNotFound   = errors.New("not found")
)

type UserRepo struct {
	DB *sql.DB
}

func NewUserRepo(db *sql.DB) *UserRepo {
	return &UserRepo{DB: db}
}

func (r *UserRepo) CreateUser(name, email, passwordHash string) (string, error) {
	var userID string
	err := r.DB.QueryRow(`
        INSERT INTO users (name, email, password_hash, role)
        VALUES ($1, $2, $3, 'user')
        RETURNING id
    `, name, email, passwordHash).Scan(&userID)

	// 23505 = unique_violation: the email column already has this value.
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == "23505" {
		return "", ErrEmailTaken
	}
	return userID, err
}

func (r *UserRepo) GetUserByEmail(email string) (*models.User, error) {
	var user models.User
	err := r.DB.QueryRow(`
        SELECT id, name, email, password_hash, role
        FROM users WHERE email=$1
    `, email).Scan(&user.ID, &user.Name, &user.Email, &user.PasswordHash, &user.Role)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *UserRepo) GetEmailByID(userID string) (string, error) {
	var email string
	err := r.DB.QueryRow(`SELECT email FROM users WHERE id=$1`, userID).Scan(&email)
	return email, err
}

func (r *UserRepo) UpsertAdmin(email, passwordHash string) error {
	_, err := r.DB.Exec(`
        INSERT INTO users (name, email, password_hash, role)
        VALUES ('Admin', $1, $2, 'admin')
        ON CONFLICT (email) DO UPDATE
        SET password_hash = EXCLUDED.password_hash, role = 'admin'
    `, email, passwordHash)
	return err
}
