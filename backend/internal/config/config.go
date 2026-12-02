// Package config reads all runtime settings from environment variables.
// Nothing secret is ever hardcoded: the server refuses to start without them.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	DSN            string
	Port           string
	JWTSecret      []byte
	UploadDir      string
	PublicBaseURL  string   // base URL of this API, used to build share links
	AllowedOrigins []string // CORS allow-list
	MaxUploadBytes int64
	AdminEmail     string // optional: bootstrap an admin account at startup
	AdminPassword  string
}

func Load() (Config, error) {
	cfg := Config{
		DSN:           os.Getenv("DB_DSN"),
		Port:          getenv("PORT", "8080"),
		JWTSecret:     []byte(os.Getenv("JWT_SECRET")),
		UploadDir:     getenv("UPLOAD_DIR", "uploads"),
		AdminEmail:    os.Getenv("ADMIN_EMAIL"),
		AdminPassword: os.Getenv("ADMIN_PASSWORD"),
	}

	if cfg.DSN == "" {
		return cfg, errors.New("DB_DSN is not set")
	}
	// HS256 is only as strong as its key. Refuse short or missing secrets.
	if len(cfg.JWTSecret) < 32 {
		return cfg, errors.New("JWT_SECRET must be set and at least 32 characters long")
	}

	cfg.PublicBaseURL = strings.TrimRight(getenv("PUBLIC_BASE_URL", "http://localhost:"+cfg.Port), "/")

	for _, o := range strings.Split(getenv("ALLOWED_ORIGINS", "http://localhost:5173"), ",") {
		if o = strings.TrimSpace(o); o != "" {
			cfg.AllowedOrigins = append(cfg.AllowedOrigins, o)
		}
	}

	mb, err := strconv.ParseInt(getenv("MAX_UPLOAD_MB", "20"), 10, 64)
	if err != nil || mb <= 0 {
		return cfg, fmt.Errorf("MAX_UPLOAD_MB must be a positive number")
	}
	cfg.MaxUploadBytes = mb << 20

	return cfg, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
