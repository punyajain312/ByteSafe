// Package service holds the business rules. It knows nothing about HTTP.
package service

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/punyajain312/bytesafe/backend/internal/apperr"
	"github.com/punyajain312/bytesafe/backend/internal/auth"
	"github.com/punyajain312/bytesafe/backend/internal/models"
	"github.com/punyajain312/bytesafe/backend/internal/store"

	"golang.org/x/crypto/bcrypt"
)

var (
	ErrInvalidCredentials = apperr.New(apperr.KindUnauthorized, "invalid_credentials", "Incorrect email or password")
	ErrSessionExpired     = apperr.New(apperr.KindUnauthorized, "session_expired", "Your session has expired. Please sign in again.")
	// ErrRefreshRace means another request used this refresh token a moment
	// ago (two browser tabs refreshing together). The client should retry;
	// by then the browser holds the new cookie.
	ErrDemoAccount = apperr.New(apperr.KindForbidden, "demo_account", "The demo account is read-only. Create a free account to upload, share and make changes.")
	ErrRefreshRace = apperr.New(apperr.KindConflict, "refresh_in_progress", "Session is being refreshed. Try again.")
)

const (
	minPasswordLen = 8
	maxPasswordLen = 72 // bcrypt silently ignores everything past 72 bytes
	// How long after a refresh token was used a second use is treated as a
	// harmless race rather than a stolen token.
	refreshRaceWindow = 10 * time.Second
)

// Session is what a successful login or refresh hands back.
type Session struct {
	User         *models.User
	AccessToken  string
	ExpiresIn    int // seconds until the access token expires
	RefreshToken string
	RefreshUntil time.Time
}

type Auth struct {
	store      *store.Store
	tokens     *auth.TokenManager
	refreshTTL time.Duration
	// dummyHash lets Login spend the same time on an unknown email as on a
	// wrong password, so response time does not reveal which emails exist.
	dummyHash []byte
}

func NewAuth(st *store.Store, tokens *auth.TokenManager, refreshTTL time.Duration) *Auth {
	dummy, _ := bcrypt.GenerateFromPassword([]byte("not-a-real-password"), bcrypt.DefaultCost)
	return &Auth{store: st, tokens: tokens, refreshTTL: refreshTTL, dummyHash: dummy}
}

func (a *Auth) Signup(ctx context.Context, name, email, password, userAgent string) (*Session, error) {
	name, email = strings.TrimSpace(name), normalizeEmail(email)
	if err := validateName(name); err != nil {
		return nil, err
	}
	if !validEmail(email) {
		return nil, apperr.Invalid("Enter a valid email address")
	}
	hash, err := hashPassword(password)
	if err != nil {
		return nil, err
	}
	user, err := a.store.CreateUser(ctx, name, email, hash)
	if err != nil {
		return nil, err
	}
	return a.startSession(ctx, user, "", userAgent)
}

func (a *Auth) Login(ctx context.Context, email, password, userAgent string) (*Session, error) {
	user, err := a.store.UserByEmail(ctx, normalizeEmail(email))
	if errors.Is(err, apperr.NotFound) {
		bcrypt.CompareHashAndPassword(a.dummyHash, []byte(password))
		return nil, ErrInvalidCredentials
	}
	if err != nil {
		return nil, err
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
		return nil, ErrInvalidCredentials
	}
	return a.startSession(ctx, user, "", userAgent)
}

// Refresh swaps a refresh token for a new access token and a new refresh
// token (rotation). A refresh token works exactly once.
//
// If a token that was already used shows up again, either two tabs raced or
// someone stole it. Within a short window we assume a race. After that we
// assume theft and revoke the whole family, which signs out both the thief
// and the real user.
func (a *Auth) Refresh(ctx context.Context, refreshToken, userAgent string) (*Session, error) {
	if refreshToken == "" {
		return nil, ErrSessionExpired
	}
	rt, used, err := a.store.UseRefreshToken(ctx, auth.HashRefreshToken(refreshToken))
	if errors.Is(err, apperr.NotFound) {
		return nil, ErrSessionExpired
	}
	if err != nil {
		return nil, err
	}
	if !used {
		// Already exchanged once, and not ended on purpose: a second use.
		if rt.UsedAt != nil && rt.RevokedAt == nil {
			if time.Since(*rt.UsedAt) < refreshRaceWindow {
				return nil, ErrRefreshRace
			}
			if err := a.store.RevokeTokenFamily(ctx, rt.FamilyID); err != nil {
				return nil, err
			}
		}
		return nil, ErrSessionExpired
	}

	user, err := a.store.UserByID(ctx, rt.UserID)
	if errors.Is(err, apperr.NotFound) {
		return nil, ErrSessionExpired
	}
	if err != nil {
		return nil, err
	}
	return a.startSession(ctx, user, rt.FamilyID, userAgent)
}

func (a *Auth) Logout(ctx context.Context, refreshToken string) error {
	if refreshToken == "" {
		return nil
	}
	return a.store.RevokeRefreshToken(ctx, auth.HashRefreshToken(refreshToken))
}

func (a *Auth) Me(ctx context.Context, userID string) (*models.User, error) {
	return a.store.UserByID(ctx, userID)
}

func (a *Auth) UpdateName(ctx context.Context, userID, name string) (*models.User, error) {
	if err := a.refuseDemo(ctx, userID); err != nil {
		return nil, err
	}
	name = strings.TrimSpace(name)
	if err := validateName(name); err != nil {
		return nil, err
	}
	return a.store.UpdateUserName(ctx, userID, name)
}

// ChangePassword checks the current password, sets the new one and signs the
// user out everywhere else, then returns a fresh session for this device.
func (a *Auth) ChangePassword(ctx context.Context, userID, current, next, userAgent string) (*Session, error) {
	user, err := a.store.UserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if user.Email == models.DemoEmail {
		return nil, ErrDemoAccount
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(current)) != nil {
		return nil, apperr.New(apperr.KindInvalid, "wrong_password", "Your current password is incorrect")
	}
	hash, err := hashPassword(next)
	if err != nil {
		return nil, err
	}
	if err := a.store.UpdatePassword(ctx, userID, hash); err != nil {
		return nil, err
	}
	if err := a.store.RevokeAllUserTokens(ctx, userID); err != nil {
		return nil, err
	}
	return a.startSession(ctx, user, "", userAgent)
}

// refuseDemo stops visitors from locking each other out of the shared demo account.
func (a *Auth) refuseDemo(ctx context.Context, userID string) error {
	user, err := a.store.UserByID(ctx, userID)
	if err != nil {
		return err
	}
	if user.Email == models.DemoEmail {
		return ErrDemoAccount
	}
	return nil
}

// EnsureAdmin creates (or resets) the admin account from config at startup,
// so no admin password ever lives in a migration file.
func (a *Auth) EnsureAdmin(ctx context.Context, email, password string) error {
	hash, err := hashPassword(password)
	if err != nil {
		return err
	}
	return a.store.UpsertAdmin(ctx, normalizeEmail(email), hash)
}

func (a *Auth) startSession(ctx context.Context, user *models.User, familyID, userAgent string) (*Session, error) {
	access, err := a.tokens.Issue(user.ID, user.Role)
	if err != nil {
		return nil, err
	}
	refresh, hash, err := auth.NewRefreshToken()
	if err != nil {
		return nil, err
	}
	until := time.Now().Add(a.refreshTTL)
	if len(userAgent) > 255 {
		userAgent = userAgent[:255]
	}
	if err := a.store.CreateRefreshToken(ctx, user.ID, familyID, hash, userAgent, until); err != nil {
		return nil, err
	}
	return &Session{
		User:         user,
		AccessToken:  access,
		ExpiresIn:    int(a.tokens.TTL().Seconds()),
		RefreshToken: refresh,
		RefreshUntil: until,
	}, nil
}

func hashPassword(password string) (string, error) {
	if len(password) < minPasswordLen {
		return "", apperr.Invalid("Password must be at least 8 characters")
	}
	if len(password) > maxPasswordLen {
		return "", apperr.Invalid("Password must be at most 72 characters")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}

func validateName(name string) error {
	if n := utf8.RuneCountInString(name); n < 1 || n > 100 {
		return apperr.Invalid("Name must be between 1 and 100 characters")
	}
	return nil
}

func validEmail(email string) bool {
	addr, err := mail.ParseAddress(email)
	// ParseAddress also accepts "Name <a@b.c>"; require the bare address.
	return err == nil && addr.Address == email && len(email) <= 254 && strings.Contains(email[strings.LastIndex(email, "@")+1:], ".")
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}
