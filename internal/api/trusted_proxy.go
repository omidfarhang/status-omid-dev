package api

import (
	"net"
	"net/http"
	"net/netip"
	"strings"

	"github.com/go-chi/chi/v5/middleware"
)

// Headers clients can spoof unless the TCP peer is a trusted reverse proxy.
var forwardedHeaderNames = []string{
	"X-Forwarded-For",
	"X-Forwarded-Proto",
	"X-Forwarded-Host",
	"X-Real-IP",
	"True-Client-IP",
}

// StripUntrustedForwardedHeaders drops X-Forwarded-* / X-Real-IP / True-Client-IP
// when the TCP peer is outside the trusted-proxy CIDR allowlist. When the allowlist
// is empty, every peer is untrusted and the headers are always removed.
//
// Run this before anything that reads those headers (HSTS, host routing, RealIP).
func StripUntrustedForwardedHeaders(trusted []netip.Prefix) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !isTrustedProxyPeer(r.RemoteAddr, trusted) {
				for _, name := range forwardedHeaderNames {
					r.Header.Del(name)
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ClientIPMiddleware resolves the client IP with chi's trusted-proxy helpers.
// With a non-empty allowlist it walks X-Forwarded-For (right-to-left) only for
// peers in that list; otherwise it uses the TCP RemoteAddr. Read via clientIP
// / middleware.GetClientIP — RemoteAddr is never mutated.
func ClientIPMiddleware(trusted []netip.Prefix) func(http.Handler) http.Handler {
	if len(trusted) == 0 {
		return middleware.ClientIPFromRemoteAddr
	}
	cidrs := make([]string, len(trusted))
	for i, p := range trusted {
		cidrs[i] = p.String()
	}
	return middleware.ClientIPFromXFF(cidrs...)
}

func isTrustedProxyPeer(remoteAddr string, trusted []netip.Prefix) bool {
	if len(trusted) == 0 {
		return false
	}
	ip, ok := parsePeerIP(remoteAddr)
	if !ok {
		return false
	}
	ip = ip.WithZone("")
	for _, p := range trusted {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

func parsePeerIP(remoteAddr string) (netip.Addr, bool) {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	ip, err := netip.ParseAddr(strings.TrimSpace(host))
	if err != nil {
		return netip.Addr{}, false
	}
	return ip.Unmap(), true
}
