package httpapi

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strings"
)

const sessionCookieName = "terraria_panel_session"

type Auth struct {
	password string
	token    string
}

func NewAuth(password string) *Auth {
	a := &Auth{password: password}
	if password != "" {
		mac := hmac.New(sha256.New, []byte(password))
		mac.Write([]byte("terraria-panel-session-v1"))
		a.token = hex.EncodeToString(mac.Sum(nil))
	}
	return a
}

func (a *Auth) Enabled() bool {
	return a.password != ""
}

func (a *Auth) VerifyPassword(candidate string) bool {
	if !a.Enabled() {
		return true
	}
	return subtle.ConstantTimeCompare([]byte(candidate), []byte(a.password)) == 1
}

func (a *Auth) IsAuthenticated(r *http.Request) bool {
	if !a.Enabled() {
		return true
	}

	if authHeader := r.Header.Get("Authorization"); strings.HasPrefix(authHeader, "Bearer ") {
		token := strings.TrimPrefix(authHeader, "Bearer ")
		if a.VerifyPassword(token) {
			return true
		}
	}

	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(a.token)) == 1
}

func (a *Auth) SetSessionCookie(w http.ResponseWriter, r *http.Request) {
	secure := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    a.token,
		Path:     "/",
		MaxAge:   7 * 24 * 3600,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   secure,
	})
}

func (a *Auth) ClearSessionCookie(w http.ResponseWriter, r *http.Request) {
	secure := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   secure,
	})
}

func (a *Auth) RequireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.IsAuthenticated(r) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{
				"error": "não autenticado",
			})
			return
		}
		next(w, r)
	}
}
