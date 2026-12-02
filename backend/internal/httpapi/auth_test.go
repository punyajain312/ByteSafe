package httpapi_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestSignupValidation(t *testing.T) {
	a := newApp(t)
	signup := func(name, email, pass string) result {
		return a.req("POST", "/auth/signup").json(map[string]string{"name": name, "email": email, "password": pass}).do()
	}

	signup("Alice", "Alice@Example.com", password).expect("signup", http.StatusCreated)
	dup := signup("Alice", "alice@example.com", password).expect("same email, different case", http.StatusConflict)
	eq(t, "duplicate code", dup.errorCode(), "email_taken")

	signup("Bob", "bob@example.com", "short").expect("short password", http.StatusBadRequest)
	signup("Bob", "bob@example.com", strings.Repeat("x", 73)).expect("password over 72 bytes", http.StatusBadRequest)
	signup("Bob", "not-an-email", password).expect("bad email", http.StatusBadRequest)
	signup("Bob", "Bob <bob@example.com>", password).expect("display-name email", http.StatusBadRequest)
	signup("", "bob@example.com", password).expect("empty name", http.StatusBadRequest)
	a.req("POST", "/auth/signup").json(map[string]any{"name": "Bob", "email": "bob@example.com", "password": password, "role": "admin"}).
		do().expect("unknown field (role)", http.StatusBadRequest)
	eq(t, "users created", a.count(`SELECT COUNT(*) FROM users WHERE role = 'user'`), 1)
}

func TestLogin(t *testing.T) {
	a := newApp(t)
	a.signup("alice")
	login := func(email, pass string) result {
		return a.req("POST", "/auth/login").json(map[string]string{"email": email, "password": pass}).do()
	}

	ok := login("ALICE@example.com", password).expect("login, email in another case", http.StatusOK)
	if strings.Contains(string(ok.Body), "password") || strings.Contains(string(ok.Body), "$2a$") {
		t.Errorf("login response leaks password data: %s", ok.Body)
	}

	// A wrong password and an unknown email must look identical, or the
	// response tells an attacker which emails have accounts.
	wrong := login("alice@example.com", "wrong-password").expect("wrong password", http.StatusUnauthorized)
	unknown := login("nobody@example.com", password).expect("unknown email", http.StatusUnauthorized)
	eq(t, "same error body", string(wrong.Body), string(unknown.Body))
}

func TestRefreshCookieAttributes(t *testing.T) {
	a := newApp(t)
	c := a.signup("alice").Cookie
	if c == nil {
		t.Fatal("no refresh cookie set")
	}
	eq(t, "HttpOnly", c.HttpOnly, true)
	eq(t, "Path", c.Path, "/api/v1/auth")
	eq(t, "SameSite", c.SameSite, http.SameSiteLaxMode)
	if c.MaxAge <= 0 {
		t.Errorf("MaxAge = %d, want positive", c.MaxAge)
	}
}

func TestRefreshRotation(t *testing.T) {
	a := newApp(t)
	first := a.signup("alice")
	refresh := func(c *http.Cookie) result { return a.req("POST", "/auth/refresh").withCookie(c).do() }

	res := refresh(first.Cookie).expect("refresh", http.StatusOK)
	second := toSession(res)
	if second.Token == "" || second.Cookie == nil || second.Cookie.Value == first.Cookie.Value {
		t.Fatalf("refresh did not rotate the token")
	}
	a.req("GET", "/me").as(second.Token).do().expect("new access token works", http.StatusOK)

	// Reusing the old token right away is treated as two tabs racing.
	race := refresh(first.Cookie).expect("immediate reuse", http.StatusConflict)
	eq(t, "race code", race.errorCode(), "refresh_in_progress")
	refresh(second.Cookie).expect("the family survives a race", http.StatusOK)

	a.req("POST", "/auth/refresh").do().expect("no cookie", http.StatusUnauthorized)
	refresh(&http.Cookie{Name: "bytesafe_refresh", Value: "made-up"}).expect("unknown token", http.StatusUnauthorized)
}

func TestRefreshTokenReuseRevokesFamily(t *testing.T) {
	a := newApp(t)
	first := a.signup("alice")
	refresh := func(c *http.Cookie) result { return a.req("POST", "/auth/refresh").withCookie(c).do() }
	second := toSession(refresh(first.Cookie).expect("refresh", http.StatusOK))

	// Pretend the first token was used long ago, then replay it: this is what
	// a stolen token looks like.
	if _, err := a.db.Exec(`UPDATE refresh_tokens SET used_at = NOW() - INTERVAL '1 hour' WHERE used_at IS NOT NULL`); err != nil {
		t.Fatal(err)
	}
	refresh(first.Cookie).expect("replay of an old token", http.StatusUnauthorized)
	refresh(second.Cookie).expect("the newest token is revoked too", http.StatusUnauthorized)
	eq(t, "live tokens left", a.count(`SELECT COUNT(*) FROM refresh_tokens WHERE revoked_at IS NULL`), 0)
}

func TestExpiredRefreshToken(t *testing.T) {
	a := newApp(t)
	s := a.signup("alice")
	if _, err := a.db.Exec(`UPDATE refresh_tokens SET expires_at = NOW() - INTERVAL '1 minute'`); err != nil {
		t.Fatal(err)
	}
	res := a.req("POST", "/auth/refresh").withCookie(s.Cookie).do().expect("expired refresh token", http.StatusUnauthorized)
	if c := res.refreshCookie(); c == nil || c.MaxAge >= 0 {
		t.Errorf("expired session should clear the cookie, got %+v", c)
	}
}

func TestLogout(t *testing.T) {
	a := newApp(t)
	s := a.signup("alice")
	res := a.req("POST", "/auth/logout").withCookie(s.Cookie).do().expect("logout", http.StatusNoContent)
	if c := res.refreshCookie(); c == nil || c.MaxAge >= 0 {
		t.Errorf("logout should clear the cookie, got %+v", c)
	}
	a.req("POST", "/auth/refresh").withCookie(s.Cookie).do().expect("refresh after logout", http.StatusUnauthorized)
	a.req("POST", "/auth/logout").do().expect("logout without a session", http.StatusNoContent)
}

func TestCookieRoutesRejectForeignOrigins(t *testing.T) {
	a := newApp(t)
	s := a.signup("alice")

	a.req("POST", "/auth/refresh").withCookie(s.Cookie).header("Origin", "https://evil.example").do().
		expect("refresh from another site", http.StatusForbidden)
	a.req("POST", "/auth/logout").withCookie(s.Cookie).header("Origin", "https://evil.example").do().
		expect("logout from another site", http.StatusForbidden)
	// The forged requests must not have consumed the token.
	a.req("POST", "/auth/refresh").withCookie(s.Cookie).header("Origin", testAppURL).do().
		expect("refresh from our own site", http.StatusOK)
}

func TestForgedAccessTokens(t *testing.T) {
	a := newApp(t)
	s := a.signup("alice")
	sign := func(method jwt.SigningMethod, key any, c jwt.MapClaims) string {
		tok, err := jwt.NewWithClaims(method, c).SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	valid := jwt.MapClaims{"sub": s.UserID, "role": "admin", "exp": time.Now().Add(time.Hour).Unix()}

	forged := map[string]string{
		"old hardcoded secret": sign(jwt.SigningMethodHS256, []byte("supersecretkey"), valid),
		"alg none":             sign(jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, valid),
		"HS512":                sign(jwt.SigningMethodHS512, []byte(testSecret), valid),
		"expired":              sign(jwt.SigningMethodHS256, []byte(testSecret), jwt.MapClaims{"sub": s.UserID, "exp": time.Now().Add(-time.Minute).Unix()}),
		"no expiry":            sign(jwt.SigningMethodHS256, []byte(testSecret), jwt.MapClaims{"sub": s.UserID}),
		"no subject":           sign(jwt.SigningMethodHS256, []byte(testSecret), jwt.MapClaims{"exp": time.Now().Add(time.Hour).Unix()}),
		"garbage":              "abc.def.ghi",
	}
	for name, token := range forged {
		a.req("GET", "/me").as(token).do().expect(name, http.StatusUnauthorized)
	}
	a.req("GET", "/me").do().expect("no token", http.StatusUnauthorized)
	a.req("GET", "/me").header("Authorization", "Basic abc").do().expect("wrong scheme", http.StatusUnauthorized)

	// A correctly signed token that claims the admin role still does not get
	// into the admin API: the role is read from the database.
	selfPromoted := sign(jwt.SigningMethodHS256, []byte(testSecret), valid)
	a.req("GET", "/me").as(selfPromoted).do().expect("signed token is accepted", http.StatusOK)
	a.req("GET", "/admin/users").as(selfPromoted).do().expect("role claim alone is not enough", http.StatusForbidden)
}

func TestProfileAndPasswordChange(t *testing.T) {
	a := newApp(t)
	phone := a.signup("alice")                       // one device
	laptop := a.login("alice@example.com", password) // another device

	var me struct{ Name, Email, Role string }
	a.req("PATCH", "/me").as(laptop.Token).json(map[string]string{"name": "  Alice Liddell "}).do().
		expect("rename", http.StatusOK).decode(&me)
	eq(t, "trimmed name", me.Name, "Alice Liddell")
	a.req("PATCH", "/me").as(laptop.Token).json(map[string]string{"name": ""}).do().expect("empty name", http.StatusBadRequest)

	change := func(current, next string) result {
		return a.req("POST", "/me/password").as(laptop.Token).json(map[string]string{"current_password": current, "new_password": next}).do()
	}
	wrong := change("not-my-password", "new-password-1").expect("wrong current password", http.StatusBadRequest)
	eq(t, "code", wrong.errorCode(), "wrong_password")
	change(password, "short").expect("weak new password", http.StatusBadRequest)

	renewed := toSession(change(password, "new-password-1").expect("change password", http.StatusOK))
	a.req("POST", "/auth/refresh").withCookie(phone.Cookie).do().expect("other device is signed out", http.StatusUnauthorized)
	a.req("POST", "/auth/refresh").withCookie(laptop.Cookie).do().expect("old session on this device is replaced", http.StatusUnauthorized)
	a.req("POST", "/auth/refresh").withCookie(renewed.Cookie).do().expect("this device stays signed in", http.StatusOK)

	a.req("POST", "/auth/login").json(map[string]string{"email": "alice@example.com", "password": password}).do().
		expect("old password", http.StatusUnauthorized)
	a.login("alice@example.com", "new-password-1")
}
