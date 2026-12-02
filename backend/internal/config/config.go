// Package config reads every runtime setting from environment variables.
// Nothing secret is hardcoded: the server refuses to start without them.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	DSN       string
	Port      string
	JWTSecret []byte

	UploadDir      string
	MaxUploadBytes int64
	// MaxAccountBytes is how much one account may hold in total, counting
	// every file at its full size. It stops one account filling the disk.
	MaxAccountBytes int64

	// AppURL is the public URL of the frontend. It is used to build share
	// links and to decide which origin may call cookie-authenticated routes.
	AppURL         string
	AllowedOrigins []string

	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration
	CookieSecure    bool
	// CookieSameSiteNone is needed only when the frontend and the API are on
	// different sites. Behind a same-origin proxy it stays false (Lax).
	CookieSameSiteNone bool

	// TrustedProxies is how many reverse proxies sit in front of the server.
	// It decides which X-Forwarded-For entry is the real client address.
	TrustedProxies   int
	RateLimitEnabled bool

	AdminEmail    string // optional: create or reset an admin at startup
	AdminPassword string

	// DemoData fills the server with sample people and files at startup.
	// It defaults to on.
	DemoData bool
}

func Load() (Config, error) {
	cfg := Config{
		DSN:           os.Getenv("DB_DSN"),
		Port:          getenv("PORT", "8080"),
		JWTSecret:     []byte(os.Getenv("JWT_SECRET")),
		UploadDir:     getenv("UPLOAD_DIR", "uploads"),
		AppURL:        strings.TrimRight(getenv("APP_URL", "http://localhost:5173"), "/"),
		AdminEmail:    os.Getenv("ADMIN_EMAIL"),
		AdminPassword: os.Getenv("ADMIN_PASSWORD"),

		AccessTokenTTL:  15 * time.Minute,
		RefreshTokenTTL: 30 * 24 * time.Hour,
	}

	if cfg.DSN == "" {
		return cfg, errors.New("DB_DSN is not set")
	}
	// HS256 is only as strong as its key. Refuse short or missing secrets.
	if len(cfg.JWTSecret) < 32 {
		return cfg, errors.New("JWT_SECRET must be set and at least 32 characters long")
	}

	cfg.AllowedOrigins = []string{cfg.AppURL}
	for _, o := range strings.Split(os.Getenv("ALLOWED_ORIGINS"), ",") {
		if o = strings.TrimRight(strings.TrimSpace(o), "/"); o != "" && o != cfg.AppURL {
			cfg.AllowedOrigins = append(cfg.AllowedOrigins, o)
		}
	}

	mb, err := positiveInt("MAX_UPLOAD_MB", 25)
	if err != nil {
		return cfg, err
	}
	cfg.MaxUploadBytes = int64(mb) << 20

	quota, err := positiveInt("MAX_ACCOUNT_MB", 250)
	if err != nil {
		return cfg, err
	}
	cfg.MaxAccountBytes = int64(quota) << 20

	if cfg.TrustedProxies, err = nonNegativeInt("TRUSTED_PROXIES", 0); err != nil {
		return cfg, err
	}

	cfg.CookieSecure = getbool("COOKIE_SECURE", strings.HasPrefix(cfg.AppURL, "https://"))
	cfg.CookieSameSiteNone = getbool("COOKIE_SAMESITE_NONE", false)
	cfg.RateLimitEnabled = getbool("RATE_LIMIT_ENABLED", true)
	// On unless turned off: this project is shown far more often than it is
	// used, and an empty server shows nothing. Set DEMO_DATA=false to run it
	// for real.
	cfg.DemoData = getbool("DEMO_DATA", true)
	if cfg.CookieSameSiteNone && !cfg.CookieSecure {
		return cfg, errors.New("COOKIE_SAMESITE_NONE requires COOKIE_SECURE (browsers reject SameSite=None cookies without Secure)")
	}
	return cfg, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getbool(key string, fallback bool) bool {
	v, err := strconv.ParseBool(os.Getenv(key))
	if err != nil {
		return fallback
	}
	return v
}

func positiveInt(key string, fallback int) (int, error) {
	n, err := nonNegativeInt(key, fallback)
	if err == nil && n == 0 {
		err = fmt.Errorf("%s must be greater than zero", key)
	}
	return n, err
}

func nonNegativeInt(key string, fallback int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%s must be a non-negative whole number", key)
	}
	return n, nil
}
