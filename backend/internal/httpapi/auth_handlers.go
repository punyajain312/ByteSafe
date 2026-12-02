package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/punyajain312/bytesafe/backend/internal/models"
	"github.com/punyajain312/bytesafe/backend/internal/service"
)

const (
	refreshCookieName = "bytesafe_refresh"
	// The cookie is only sent to the auth endpoints, never with file requests.
	refreshCookiePath = "/api/v1/auth"
)

type sessionResponse struct {
	AccessToken string       `json:"access_token"`
	ExpiresIn   int          `json:"expires_in"`
	User        *models.User `json:"user"`
}

// writeSession sends the access token in the JSON body and the refresh token
// in an HttpOnly cookie. JavaScript can read the body but not the cookie, so
// a script injected into the page cannot steal the long-lived token.
func (a *API) writeSession(w http.ResponseWriter, status int, s *service.Session) {
	http.SetCookie(w, a.refreshCookie(s.RefreshToken, int(a.cfg.RefreshTokenTTL.Seconds())))
	writeJSON(w, status, sessionResponse{AccessToken: s.AccessToken, ExpiresIn: s.ExpiresIn, User: s.User})
}

func (a *API) refreshCookie(value string, maxAge int) *http.Cookie {
	c := &http.Cookie{
		Name:     refreshCookieName,
		Value:    value,
		Path:     refreshCookiePath,
		MaxAge:   maxAge, // negative deletes the cookie
		HttpOnly: true,
		Secure:   a.cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
	}
	if a.cfg.CookieSameSiteNone {
		c.SameSite = http.SameSiteNoneMode
	}
	return c
}

func (a *API) handleSignup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	session, err := a.auth.Signup(r.Context(), req.Name, req.Email, req.Password, r.UserAgent())
	if err != nil {
		writeError(w, r, err)
		return
	}
	a.writeSession(w, http.StatusCreated, session)
}

func (a *API) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}

	// Per-account limit, on top of the per-IP limit from the middleware.
	if a.loginLimiter != nil {
		key := strings.ToLower(strings.TrimSpace(req.Email))
		if ok, retryAfter := a.loginLimiter.allow(key); !ok {
			writeRateLimited(w, retryAfter)
			return
		}
	}

	session, err := a.auth.Login(r.Context(), req.Email, req.Password, r.UserAgent())
	if err != nil {
		writeError(w, r, err)
		return
	}
	a.writeSession(w, http.StatusOK, session)
}

func (a *API) handleRefresh(w http.ResponseWriter, r *http.Request) {
	var token string
	if c, err := r.Cookie(refreshCookieName); err == nil {
		token = c.Value
	}
	session, err := a.auth.Refresh(r.Context(), token, r.UserAgent())
	if err != nil {
		if errors.Is(err, service.ErrSessionExpired) {
			http.SetCookie(w, a.refreshCookie("", -1))
		}
		writeError(w, r, err)
		return
	}
	a.writeSession(w, http.StatusOK, session)
}

func (a *API) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(refreshCookieName); err == nil {
		if err := a.auth.Logout(r.Context(), c.Value); err != nil {
			writeError(w, r, err)
			return
		}
	}
	http.SetCookie(w, a.refreshCookie("", -1))
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) handleMe(w http.ResponseWriter, r *http.Request) {
	user, err := a.auth.Me(r.Context(), userID(r.Context()))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (a *API) handleUpdateMe(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	user, err := a.auth.UpdateName(r.Context(), userID(r.Context()), req.Name)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (a *API) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	session, err := a.auth.ChangePassword(r.Context(), userID(r.Context()), req.CurrentPassword, req.NewPassword, r.UserAgent())
	if err != nil {
		writeError(w, r, err)
		return
	}
	a.writeSession(w, http.StatusOK, session)
}

func (a *API) handleStats(w http.ResponseWriter, r *http.Request) {
	stats, err := a.files.Stats(r.Context(), userID(r.Context()))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}
