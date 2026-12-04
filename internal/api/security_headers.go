package api

import (
	"net/http"
	"strings"
)

// Baseline CSP for the embedded SPA.
// style-src-attr allows React inline style attributes; style-src 'self' blocks
// injected <style> blocks. img-src allows https: for optional remote brand assets.
const contentSecurityPolicy = "default-src 'self'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'; object-src 'none'; script-src 'self'; style-src 'self'; style-src-attr 'unsafe-inline'; img-src 'self' data: blob: https:; font-src 'self'; connect-src 'self'; worker-src 'none'; frame-src 'none'; media-src 'none'; upgrade-insecure-requests"

// SecurityHeaders sets browser hardening headers on every response.
// HSTS is only added when the request is HTTPS (or X-Forwarded-Proto=https after
// StripUntrustedForwardedHeaders kept that header for a TRUSTED_PROXIES peer),
// so loopback HTTP behind TLS-terminating nginx is not polluted with HSTS on
// plain responses; nginx examples own HSTS at the edge.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Frame-Options", "DENY")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		if requestIsHTTPS(r) {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}

func requestIsHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}
