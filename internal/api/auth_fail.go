package api

import (
	"log"
	"net/http"
)

// logAuthFail writes a stable, username-free line for host fail2ban filters.
// Format: auth_fail ip=<ip> path=<path> reason=<reason>
func logAuthFail(r *http.Request, reason string) {
	path := r.URL.Path
	if path == "" {
		path = "/"
	}
	log.Printf("auth_fail ip=%s path=%s reason=%s", clientIP(r), path, reason)
}
