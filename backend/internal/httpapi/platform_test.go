package httpapi_test

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/punyajain312/bytesafe/backend/internal/db"
	"github.com/punyajain312/bytesafe/backend/internal/httpapi"
	"github.com/punyajain312/bytesafe/backend/migrations"
)

func withLimits(l httpapi.Limits) func(*options) {
	return func(o *options) { o.limits = &l }
}

var relaxed = httpapi.Limit{Burst: 1000, Every: time.Millisecond}

func TestRateLimitOnAuthRoutes(t *testing.T) {
	a := newApp(t, withLimits(httpapi.Limits{
		API:     relaxed,
		Auth:    httpapi.Limit{Burst: 3, Every: time.Hour},
		Session: relaxed,
		Login:   relaxed,
	}))
	login := func() result {
		return a.req("POST", "/auth/login").json(map[string]string{"email": "x@example.com", "password": "wrong-password"}).do()
	}
	for i := range 3 {
		login().expect("attempt "+strconv.Itoa(i+1), http.StatusUnauthorized)
	}
	blocked := login().expect("attempt 4", http.StatusTooManyRequests)
	eq(t, "code", blocked.errorCode(), "rate_limited")
	if secs, err := strconv.Atoi(blocked.Header.Get("Retry-After")); err != nil || secs < 1 {
		t.Errorf("Retry-After = %q, want a positive number of seconds", blocked.Header.Get("Retry-After"))
	}
	// The limit is shared by all auth routes, and does not touch other routes.
	a.req("POST", "/auth/signup").json(map[string]string{"name": "a", "email": "a@example.com", "password": password}).do().
		expect("signup while limited", http.StatusTooManyRequests)
	a.req("GET", "/public/files").do().expect("non-auth route", http.StatusOK)
	// Refreshing a session has its own budget, so reloading the page a few
	// times never counts as sign-in attempts.
	a.req("POST", "/auth/refresh").do().expect("refresh is not held back by the auth limit", http.StatusUnauthorized)
}

func TestLoginLimitIsPerAccount(t *testing.T) {
	a := newApp(t, withLimits(httpapi.Limits{
		API:     relaxed,
		Auth:    relaxed,
		Session: relaxed,
		Login:   httpapi.Limit{Burst: 2, Every: time.Hour},
	}))
	a.signup("alice")
	a.signup("bob")
	try := func(email, pass string) result {
		return a.req("POST", "/auth/login").json(map[string]string{"email": email, "password": pass}).do()
	}
	try("alice@example.com", "guess-1").expect("guess 1", http.StatusUnauthorized)
	try("ALICE@example.com ", "guess-2").expect("guess 2 (same account, different spelling)", http.StatusUnauthorized)
	try("alice@example.com", password).expect("even the right password is held back", http.StatusTooManyRequests)
	try("bob@example.com", password).expect("other accounts are unaffected", http.StatusOK)
}

func TestRateLimitUsesTrustedProxyHop(t *testing.T) {
	// The production chain: "browser, Vercel, Cloudflare, Render-internal".
	a := newApp(t,
		withLimits(httpapi.Limits{API: httpapi.Limit{Burst: 2, Every: time.Hour}, Auth: relaxed, Session: relaxed, Login: relaxed}),
		func(o *options) { o.trustedHops = 4 },
	)
	get := func(forwardedFor string) int {
		return a.req("GET", "/public/files").header("X-Forwarded-For", forwardedFor).do().Status
	}
	const proxies = ", 3.6.38.247, 104.23.160.190, 10.30.40.187"

	// The proxies in between change from request to request; the client does not.
	eq(t, "client A, 1st", get("203.0.113.7"+proxies), http.StatusOK)
	eq(t, "client A, 2nd, via other proxies", get("203.0.113.7, 3.6.99.1, 104.23.1.1, 10.1.1.1"), http.StatusOK)
	eq(t, "client A, 3rd", get("203.0.113.7"+proxies), http.StatusTooManyRequests)
	eq(t, "client B has its own budget", get("198.51.100.9"+proxies), http.StatusOK)

	// A request that skipped the first proxy has one entry fewer. Its
	// leftmost entry is the address the next proxy saw.
	eq(t, "direct caller, 1st", get("192.0.2.50, 104.23.216.31, 10.25.84.5"), http.StatusOK)
	eq(t, "direct caller, 2nd", get("192.0.2.50, 104.23.9.9, 10.9.9.9"), http.StatusOK)
	eq(t, "direct caller, 3rd", get("192.0.2.50, 104.23.216.31, 10.25.84.5"), http.StatusTooManyRequests)
}

// What the live deployment actually does: the frontend host sometimes passes
// a forged X-Forwarded-For straight through, but always sets its own header.
func TestRateLimitIgnoresForgedForwardingThroughFrontend(t *testing.T) {
	a := newApp(t,
		withLimits(httpapi.Limits{API: httpapi.Limit{Burst: 2, Every: time.Hour}, Auth: relaxed, Session: relaxed, Login: relaxed}),
		func(o *options) { o.trustedHops = 4 },
	)
	get := func(forged, real string) int {
		return a.req("GET", "/public/files").
			header("X-Forwarded-For", forged+", 3.6.38.247, 104.23.160.190, 10.30.40.187").
			header("X-Vercel-Proxied-For", real).do().Status
	}
	eq(t, "1st", get("10.9.8.1", "203.0.113.7"), http.StatusOK)
	eq(t, "2nd, different forged address", get("10.9.8.2", "203.0.113.7"), http.StatusOK)
	eq(t, "3rd, different forged address", get("10.9.8.3", "203.0.113.7"), http.StatusTooManyRequests)
	eq(t, "another visitor", get("10.9.8.3", "198.51.100.9"), http.StatusOK)
}

// Someone calling the API host directly can forge every client header. They
// get a bigger budget that way, but the address that connected to our first
// proxy cannot be forged, and it has a cap too.
func TestRateLimitBackstopForDirectCallers(t *testing.T) {
	a := newApp(t,
		withLimits(httpapi.Limits{API: httpapi.Limit{Burst: 2, Every: time.Hour}, Auth: relaxed, Session: relaxed, Login: relaxed}),
		func(o *options) { o.trustedHops = 4 },
	)
	// "forged, attacker's real IP, Cloudflare, Render-internal"
	get := func(i int) int {
		return a.req("GET", "/public/files").
			header("X-Forwarded-For", fmt.Sprintf("10.0.%d.%d, 192.0.2.66, 104.23.216.31, 10.25.84.5", i/250, i%250)).
			header("X-Vercel-Proxied-For", fmt.Sprintf("172.16.%d.%d", i/250, i%250)).do().Status
	}
	const backstop = 2 * 20 // burst times the backstop factor
	for i := range backstop {
		if code := get(i); code != http.StatusOK {
			t.Fatalf("request %d with a fresh forged address: got %d, want 200", i+1, code)
		}
	}
	eq(t, "request past the backstop", get(backstop), http.StatusTooManyRequests)
}

func TestCORS(t *testing.T) {
	a := newApp(t)
	pre := a.req("OPTIONS", "/files").header("Origin", testAppURL).header("Access-Control-Request-Method", "POST").do().
		expect("preflight from our frontend", http.StatusNoContent)
	eq(t, "allow origin", pre.Header.Get("Access-Control-Allow-Origin"), testAppURL)
	eq(t, "allow credentials", pre.Header.Get("Access-Control-Allow-Credentials"), "true")

	other := a.req("GET", "/public/files").header("Origin", "https://evil.example").do().expect("request from another origin", http.StatusOK)
	eq(t, "no CORS headers for other origins", other.Header.Get("Access-Control-Allow-Origin"), "")
}

func TestRoutingAndErrorShape(t *testing.T) {
	a := newApp(t)
	a.req("GET", "/healthz").do().expect("health", http.StatusOK)
	a.req("GET", "/auth/login").do().expect("wrong method", http.StatusMethodNotAllowed)

	missing := a.req("GET", "/nope").do().expect("unknown route", http.StatusNotFound)
	eq(t, "error code", missing.errorCode(), "not_found")
	eq(t, "content type", missing.Header.Get("Content-Type"), "application/json; charset=utf-8")
	if missing.Header.Get("X-Request-ID") == "" {
		t.Error("response has no X-Request-ID")
	}
	eq(t, "cache-control", missing.Header.Get("Cache-Control"), "no-store")

	bad := a.req("POST", "/auth/login")
	bad.body = http.NoBody
	bad.header("Content-Type", "application/json").do().expect("empty JSON body", http.StatusBadRequest)
}

func TestMigrationsAreIdempotent(t *testing.T) {
	a := newApp(t)
	if err := db.Migrate(context.Background(), a.db, migrations.FS); err != nil {
		t.Fatalf("second migrate run: %v", err)
	}
	eq(t, "recorded migrations", a.count(`SELECT COUNT(*) FROM schema_migrations`), 7)
}
