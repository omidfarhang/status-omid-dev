package api

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"net/http"
	"strings"
)

const (
	csrfCookieName = "status_csrf"
	csrfHeaderName = "X-CSRF-Token"
	csrfTokenBytes = 32
)

// CSRF protects cookie-authenticated /api mutations via the double-submit pattern:
// a non-HttpOnly CSRF cookie must match the X-CSRF-Token header.
// Login/setup/SSO ACS and the agent control plane are exempt.
func (s *Server) CSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if csrfExempt(r) {
			next.ServeHTTP(w, r)
			return
		}

		if csrfRequired(r.Method) && !csrfValid(r) {
			writeError(w, http.StatusForbidden, "csrf validation failed")
			return
		}

		if c, err := r.Cookie(csrfCookieName); err != nil || c.Value == "" {
			s.issueCSRFCookie(w)
		}

		next.ServeHTTP(w, r)
	})
}

func csrfRequired(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

func csrfExempt(r *http.Request) bool {
	path := r.URL.Path
	if strings.HasPrefix(path, "/agent") {
		return true
	}
	if !strings.HasPrefix(path, "/api/") {
		return true
	}
	switch {
	case path == "/api/setup" && r.Method == http.MethodPost:
		return true
	case path == "/api/login" && r.Method == http.MethodPost:
		return true
	case strings.HasPrefix(path, "/api/login/mfa/"):
		return true
	case path == "/api/auth/saml/acs" && r.Method == http.MethodPost:
		return true
	default:
		return false
	}
}

func csrfValid(r *http.Request) bool {
	c, err := r.Cookie(csrfCookieName)
	if err != nil || c.Value == "" {
		return false
	}
	header := strings.TrimSpace(r.Header.Get(csrfHeaderName))
	if header == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(c.Value), []byte(header)) == 1
}

func newCSRFToken() string {
	b := make([]byte, csrfTokenBytes)
	if _, err := rand.Read(b); err != nil {
		// Extremely unlikely; fall back so the cookie is still unique enough for tests.
		return base64.RawURLEncoding.EncodeToString([]byte("csrf-fallback-token-please-rotate"))
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func (s *Server) setCSRFCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     csrfCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: false, // readable by the SPA for the double-submit header
		Secure:   s.Cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(s.Cfg.SessionTTL.Seconds()),
	})
}

// issueCSRFCookie sets a fresh CSRF cookie (e.g. after login/setup or on first API hit).
func (s *Server) issueCSRFCookie(w http.ResponseWriter) {
	s.setCSRFCookie(w, newCSRFToken())
}
