package httpapi

import (
	"context"
	"database/sql"
	"net/http"

	"github.com/punyajain312/bytesafe/backend/internal/auth"
	"github.com/punyajain312/bytesafe/backend/internal/config"
	"github.com/punyajain312/bytesafe/backend/internal/demo"
	"github.com/punyajain312/bytesafe/backend/internal/models"
	"github.com/punyajain312/bytesafe/backend/internal/service"
	"github.com/punyajain312/bytesafe/backend/internal/storage"
	"github.com/punyajain312/bytesafe/backend/internal/store"
)

// API holds everything the handlers need.
type API struct {
	cfg    config.Config
	store  *store.Store
	tokens *auth.TokenManager
	auth   *service.Auth
	files  *service.Files
	admin  *service.Admin

	apiLimiter     *rateLimiter
	authLimiter    *rateLimiter
	sessionLimiter *rateLimiter
	loginLimiter   *rateLimiter
}

// New wires configuration, storage, services and routes into one
// http.Handler. main() and the tests both build the app through New, so the
// tests exercise exactly what runs in production.
//
// ctx controls background work (rate-limiter cleanup); cancel it on shutdown.
func New(ctx context.Context, cfg config.Config, database *sql.DB, limits Limits) (http.Handler, error) {
	blobs, err := storage.NewLocal(cfg.UploadDir)
	if err != nil {
		return nil, err
	}

	st := store.New(database)
	tokens := auth.NewTokenManager(cfg.JWTSecret, cfg.AccessTokenTTL)
	files := service.NewFiles(st, blobs, cfg.AppURL)

	a := &API{
		cfg:    cfg,
		store:  st,
		tokens: tokens,
		auth:   service.NewAuth(st, tokens, cfg.RefreshTokenTTL),
		files:  files,
		admin:  service.NewAdmin(st, files),
	}
	if cfg.RateLimitEnabled {
		a.apiLimiter = newRateLimiter(ctx, limits.API)
		a.authLimiter = newRateLimiter(ctx, limits.Auth)
		a.sessionLimiter = newRateLimiter(ctx, limits.Session)
		a.loginLimiter = newRateLimiter(ctx, limits.Login)
	}

	if cfg.AdminEmail != "" && cfg.AdminPassword != "" {
		if err := a.auth.EnsureAdmin(ctx, cfg.AdminEmail, cfg.AdminPassword); err != nil {
			return nil, err
		}
	}
	if err := st.DeleteStaleRefreshTokens(ctx); err != nil {
		return nil, err
	}

	return a.routes(), nil
}

func (a *API) routes() http.Handler {
	mux := http.NewServeMux()

	// Each helper wraps a handler in the checks that group of routes needs.
	public := func(h http.HandlerFunc) http.Handler { return h }
	authRoute := func(h http.HandlerFunc) http.Handler { return chain(h, a.limitByIP(a.authLimiter)) }
	cookieRoute := func(h http.HandlerFunc) http.Handler {
		return chain(h, a.limitByIP(a.sessionLimiter), a.requireSameSite)
	}
	user := func(h http.HandlerFunc) http.Handler { return chain(h, a.requireAuth) }
	admin := func(h http.HandlerFunc) http.Handler { return chain(h, a.requireAuth, a.requireAdmin) }

	// Patterns include the method (Go 1.22+): the wrong method gets 405 from
	// the router and never reaches a handler.
	mux.Handle("GET /healthz", public(a.handleHealth))
	mux.Handle("GET /api/v1/meta", public(a.handleMeta))
	// TEMPORARY: shows which forwarding headers reach the server. Remove once
	// the proxy chain in production is understood.
	mux.HandleFunc("GET /api/v1/debug-forwarding", func(w http.ResponseWriter, r *http.Request) {
		out := map[string]any{"remote_addr": r.RemoteAddr, "detected_client_ip": a.clientIP(r), "trusted_proxies": a.cfg.TrustedProxies, "rate_limit": a.cfg.RateLimitEnabled}
		for _, h := range []string{"X-Forwarded-For", "X-Real-Ip", "Cf-Connecting-Ip", "True-Client-Ip", "X-Vercel-Forwarded-For", "X-Vercel-Proxied-For", "Forwarded", "Cf-Ray", "X-Vercel-Id"} {
			out[h] = r.Header.Values(h)
		}
		writeJSON(w, http.StatusOK, out)
	})

	const v1 = "/api/v1"

	// Sessions
	mux.Handle("POST "+v1+"/auth/signup", authRoute(a.handleSignup))
	mux.Handle("POST "+v1+"/auth/login", authRoute(a.handleLogin))
	mux.Handle("POST "+v1+"/auth/refresh", cookieRoute(a.handleRefresh))
	mux.Handle("POST "+v1+"/auth/logout", cookieRoute(a.handleLogout))

	// The signed-in user
	mux.Handle("GET "+v1+"/me", user(a.handleMe))
	mux.Handle("PATCH "+v1+"/me", user(a.handleUpdateMe))
	mux.Handle("POST "+v1+"/me/password", chain(http.HandlerFunc(a.handleChangePassword), a.limitByIP(a.authLimiter), a.requireAuth))
	mux.Handle("GET "+v1+"/me/stats", user(a.handleStats))

	// Files
	mux.Handle("GET "+v1+"/files", user(a.handleListFiles))
	mux.Handle("POST "+v1+"/files", user(a.handleUpload))
	mux.Handle("POST "+v1+"/files/bulk", user(a.handleBulk))
	mux.Handle("PATCH "+v1+"/files/{id}", user(a.handleRenameFile))
	mux.Handle("DELETE "+v1+"/files/{id}", user(a.handleDeleteFile))
	mux.Handle("GET "+v1+"/files/{id}/download", user(a.handleDownload))
	mux.Handle("GET "+v1+"/files/{id}/thumbnail", user(a.handleThumbnail))

	// Sharing
	mux.Handle("PUT "+v1+"/files/{id}/public", user(a.handlePublish))
	mux.Handle("DELETE "+v1+"/files/{id}/public", user(a.handleUnpublish))
	mux.Handle("GET "+v1+"/files/{id}/shares", user(a.handleListRecipients))
	mux.Handle("POST "+v1+"/files/{id}/shares", user(a.handleShareWithUser))
	mux.Handle("DELETE "+v1+"/files/{id}/shares", user(a.handleUnshare))

	// Public files: no sign-in
	mux.Handle("GET "+v1+"/public/files", public(a.handleListPublic))
	mux.Handle("GET "+v1+"/public/files/{shareID}", public(a.handleGetPublic))
	mux.Handle("GET "+v1+"/public/files/{shareID}/download", public(a.handlePublicDownload))
	mux.Handle("GET "+v1+"/public/files/{shareID}/thumbnail", public(a.handlePublicThumbnail))

	// Admin
	mux.Handle("GET "+v1+"/admin/stats", admin(a.handleAdminStats))
	mux.Handle("GET "+v1+"/admin/users", admin(a.handleAdminUsers))
	mux.Handle("PATCH "+v1+"/admin/users/{id}", admin(a.handleAdminSetRole))
	mux.Handle("DELETE "+v1+"/admin/users/{id}", admin(a.handleAdminDeleteUser))
	mux.Handle("GET "+v1+"/admin/files", admin(a.handleAdminFiles))
	mux.Handle("DELETE "+v1+"/admin/files/{id}", admin(a.handleAdminDeleteFile))
	mux.Handle("DELETE "+v1+"/admin/files/{id}/public", admin(a.handleAdminUnpublish))

	// Outermost first: every request gets an id, panic recovery and an access
	// log line; CORS answers preflights before rate limiting or auth run.
	return chain(jsonNotFound(mux),
		withRequestID,
		withRecover,
		a.withAccessLog,
		withSecurityHeaders,
		a.withCORS,
		a.limitByIP(a.apiLimiter),
	)
}

// handleMeta tells the frontend the few server settings it needs, so they
// are configured in one place and cannot drift apart.
func (a *API) handleMeta(w http.ResponseWriter, r *http.Request) {
	meta := map[string]any{"max_upload_bytes": a.cfg.MaxUploadBytes, "demo": nil}
	if a.cfg.DemoData {
		meta["demo"] = map[string]string{"email": models.DemoEmail, "password": demo.Password}
	}
	w.Header().Set("Cache-Control", "public, max-age=300")
	writeJSON(w, http.StatusOK, meta)
}

func (a *API) handleHealth(w http.ResponseWriter, r *http.Request) {
	if err := a.store.Ping(r.Context()); err != nil {
		writeErrorBody(w, http.StatusServiceUnavailable, "unavailable", "Database is not reachable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// jsonNotFound makes "no such route" (404) and "wrong method" (405) use the
// same JSON error shape as every other response. The standard mux answers
// those two cases itself, in plain text.
func jsonNotFound(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fallback, pattern := mux.Handler(r)
		if pattern != "" {
			mux.ServeHTTP(w, r)
			return
		}
		// Ask the mux's own fallback what it would say, without sending it.
		probe := &statusProbe{header: http.Header{}}
		fallback.ServeHTTP(probe, r)
		if probe.status == http.StatusMethodNotAllowed {
			w.Header().Set("Allow", probe.header.Get("Allow"))
			writeErrorBody(w, http.StatusMethodNotAllowed, "method_not_allowed", "That method is not allowed on this endpoint")
			return
		}
		writeErrorBody(w, http.StatusNotFound, "not_found", "No such endpoint")
	})
}

// statusProbe is a ResponseWriter that only remembers the status and headers.
type statusProbe struct {
	header http.Header
	status int
}

func (p *statusProbe) Header() http.Header         { return p.header }
func (p *statusProbe) Write(b []byte) (int, error) { return len(b), nil }
func (p *statusProbe) WriteHeader(status int)      { p.status = status }
