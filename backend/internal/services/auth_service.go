package services

import (
	"errors"
	"net/mail"
	"strings"

	"balkanid-capstone/internal/auth"
	"balkanid-capstone/internal/models"
	"balkanid-capstone/internal/repo"

	"golang.org/x/crypto/bcrypt"
)

var (
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrInvalidInput       = errors.New("invalid input")
	ErrEmailTaken         = repo.ErrEmailTaken
)

const minPasswordLen = 8

type AuthService struct {
	Repo   *repo.UserRepo
	Tokens *auth.TokenManager
}

func NewAuthService(r *repo.UserRepo, tokens *auth.TokenManager) *AuthService {
	return &AuthService{Repo: r, Tokens: tokens}
}

func (s *AuthService) Signup(creds models.Credentials) (string, error) {
	creds.Email = normalizeEmail(creds.Email)
	creds.Name = strings.TrimSpace(creds.Name)

	if _, err := mail.ParseAddress(creds.Email); err != nil || creds.Name == "" {
		return "", ErrInvalidInput
	}
	// bcrypt silently ignores everything past 72 bytes, so reject it instead.
	if len(creds.Password) < minPasswordLen || len(creds.Password) > 72 {
		return "", ErrInvalidInput
	}

	hashed, err := bcrypt.GenerateFromPassword([]byte(creds.Password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return s.Repo.CreateUser(creds.Name, creds.Email, string(hashed))
}

// Login checks the password and returns a signed token plus the user's role.
// requireAdmin makes the same check reject anyone who is not an admin.
func (s *AuthService) Login(creds models.Credentials, requireAdmin bool) (string, string, error) {
	user, err := s.Repo.GetUserByEmail(normalizeEmail(creds.Email))
	if err != nil {
		return "", "", ErrInvalidCredentials
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(creds.Password)) != nil {
		return "", "", ErrInvalidCredentials
	}
	if requireAdmin && user.Role != "admin" {
		return "", "", ErrInvalidCredentials
	}

	token, err := s.Tokens.Issue(user.ID, user.Role)
	if err != nil {
		return "", "", err
	}
	return token, user.Role, nil
}

// EnsureAdmin creates (or resets) the admin account from config at startup,
// so no admin password ever lives in a migration file.
func (s *AuthService) EnsureAdmin(email, password string) error {
	if len(password) < minPasswordLen || len(password) > 72 {
		return ErrInvalidInput
	}
	hashed, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.Repo.UpsertAdmin(normalizeEmail(email), string(hashed))
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}
