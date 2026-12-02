// Package auth issues and verifies the JWTs used by every protected route.
package auth

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const tokenTTL = time.Hour

var ErrInvalidToken = errors.New("invalid token")

type claims struct {
	UserID string `json:"user_id"`
	Role   string `json:"role"`
	jwt.RegisteredClaims
}

// TokenManager signs and verifies tokens with one secret loaded from config.
type TokenManager struct {
	key []byte
}

func NewTokenManager(secret []byte) *TokenManager {
	return &TokenManager{key: secret}
}

func (m *TokenManager) Issue(userID, role string) (string, error) {
	now := time.Now()
	c := claims{
		UserID: userID,
		Role:   role,
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(tokenTTL)),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(m.key)
}

// Parse returns the user id and role carried by a valid token.
// Only HS256 is accepted, so a token signed with "none" or another
// algorithm is rejected even if its payload looks right.
func (m *TokenManager) Parse(tokenString string) (userID, role string, err error) {
	var c claims
	token, err := jwt.ParseWithClaims(tokenString, &c,
		func(*jwt.Token) (interface{}, error) { return m.key, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
	)
	if err != nil || !token.Valid || c.UserID == "" {
		return "", "", ErrInvalidToken
	}
	return c.UserID, c.Role, nil
}
