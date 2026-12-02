package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/punyajain312/bytesafe/backend/internal/apperr"
	"github.com/punyajain312/bytesafe/backend/internal/models"
)

// Context keys are a private type, so no other package can collide with them.
type ctxKey int

const (
	ctxRequestID ctxKey = iota
	ctxUserID
	ctxRole
)

func requestID(ctx context.Context) string { v, _ := ctx.Value(ctxRequestID).(string); return v }
func userID(ctx context.Context) string    { v, _ := ctx.Value(ctxUserID).(string); return v }

type middleware func(http.Handler) http.Handler

// chain applies middleware so that the first one listed runs first.
func chain(h http.Handler, mws ...middleware) http.Handler {
	for i := len(mws) - 1; i >= 0; i-- {
		h = mws[i](h)
	}
	return h
}

// withRequestID gives every request an id that appears in the response
// header and in every log line, so one failing request can be traced.
func withRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		buf := make([]byte, 8)
		rand.Read(buf)
		id := hex.EncodeToString(buf)
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxRequestID, id)))
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// Unwrap lets http.ResponseController reach the real writer (flush, deadlines).
func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

func (a *API) withAccessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		if r.URL.Path == "/healthz" {
			return // health checks arrive every few seconds; do not log them
		}
		slog.Info("request",
			"request_id", requestID(r.Context()),
			"method", r.Method,
			"path", r.URL.Path, // the path only: query strings can hold emails
			"status", rec.status,
			"duration_ms", time.Since(start).Milliseconds(),
			"ip", a.clientIP(r),
		)
	})
}

// withRecover turns a panic in any handler into a 500 instead of a dropped
// connection, and logs the stack trace.
func withRecover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				if rec == http.ErrAbortHandler {
					panic(rec)
				}
				slog.Error("panic", "request_id", requestID(r.Context()), "panic", rec, "stack", string(debug.Stack()))
				writeErrorBody(w, http.StatusInternalServerError, "internal_error", "Something went wrong on our side")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		// API responses are per-user; never let a shared cache store them.
		h.Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// withCORS allows the configured frontend origins to call the API from a
// browser. Behind a same-origin proxy no request carries a foreign Origin and
// this does nothing.
func (a *API) withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && a.originAllowed(origin) {
			h := w.Header()
			h.Set("Access-Control-Allow-Origin", origin)
			h.Set("Access-Control-Allow-Credentials", "true") // the refresh cookie
			h.Add("Vary", "Origin")
			h.Set("Access-Control-Expose-Headers", "X-Request-ID, Retry-After")
			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE")
				h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
				h.Set("Access-Control-Max-Age", "600")
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (a *API) originAllowed(origin string) bool {
	for _, o := range a.cfg.AllowedOrigins {
		if o == origin {
			return true
		}
	}
	return false
}

// requireSameSite protects the routes that authenticate with the refresh
// cookie. A browser attaches cookies automatically, so another website could
// try to trigger these requests (CSRF). Browsers always send an Origin header
// on cross-site POSTs; reject any origin that is not ours.
func (a *API) requireSameSite(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := r.Header.Get("Origin"); origin != "" && !a.originAllowed(origin) {
			writeError(w, r, apperr.Forbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// requireAuth checks the "Authorization: Bearer <token>" header and puts the
// caller's id and role into the request context.
func (a *API) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || token == "" {
			writeError(w, r, apperr.Unauthorized)
			return
		}
		id, role, err := a.tokens.Parse(token)
		if err != nil {
			writeError(w, r, apperr.New(apperr.KindUnauthorized, "token_expired", "Your access token is invalid or has expired"))
			return
		}
		ctx := context.WithValue(r.Context(), ctxUserID, id)
		ctx = context.WithValue(ctx, ctxRole, role)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// requireAdmin runs after requireAuth. It reads the role from the database
// on every request instead of trusting the role inside the token, so an admin
// who was demoted or deleted loses access immediately, not when their token
// expires.
func (a *API) requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, err := a.auth.Me(r.Context(), userID(r.Context()))
		if err != nil || user.Role != models.RoleAdmin {
			writeError(w, r, apperr.Forbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// clientIP returns the address rate limits are keyed on.
//
// X-Forwarded-For is a list each proxy appends to: "client, proxy1, proxy2".
// Anything a client sends in that header arrives at the left end, so the left
// side cannot be trusted. With TrustedProxies = n, the client is the n-th
// entry from the right: the address the outermost proxy we rely on reported.
//
// In production the chain is browser -> Vercel -> Cloudflare -> Render, and
// the header arrives as "browser, Vercel, Cloudflare, Render-internal", so
// n is 4. (Vercel replaces whatever the browser sent, so entry 4 is real.)
//
// If there are fewer entries than expected, the request skipped a proxy, for
// example by calling the API host directly. Then the leftmost entry is used:
// with nothing extra in the list, it is the address the first proxy saw.
func (a *API) clientIP(r *http.Request) string {
	if n := a.cfg.TrustedProxies; n > 0 {
		var hops []string
		for _, header := range r.Header.Values("X-Forwarded-For") {
			for _, hop := range strings.Split(header, ",") {
				if hop = strings.TrimSpace(hop); hop != "" {
					hops = append(hops, hop)
				}
			}
		}
		if len(hops) >= n {
			return hops[len(hops)-n]
		}
		if len(hops) > 0 {
			return hops[0]
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
