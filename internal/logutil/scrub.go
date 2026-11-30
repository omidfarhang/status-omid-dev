package logutil

import (
	"regexp"
	"strings"
)

var (
	bearerRe = regexp.MustCompile(`(?i)(Bearer\s+)[A-Za-z0-9._\-+=/]+`)
	basicRe  = regexp.MustCompile(`(?i)(Basic\s+)[A-Za-z0-9+/=]+`)
	// Query/form style secrets: password=, token=, secret=, api_key=, authorization=
	querySecretRe = regexp.MustCompile(`(?i)((?:password|passwd|token|secret|api[_-]?key|authorization|status_session|status_token)=)[^&\s"']+`)
	// JSON-ish secrets
	jsonSecretRe = regexp.MustCompile(`(?i)("(?:password|passwd|token|secret|api[_-]?key|authorization|status_token)"\s*:\s*")[^"]*(")`)
	// Cookie header values for session
	cookieSecretRe = regexp.MustCompile(`(?i)(status_session=)[^;\s]+`)
)

// Scrub redacts common secret patterns from log lines (tokens, passwords, cookies).
func Scrub(s string) string {
	if s == "" {
		return s
	}
	out := s
	out = bearerRe.ReplaceAllString(out, `${1}***`)
	out = basicRe.ReplaceAllString(out, `${1}***`)
	out = querySecretRe.ReplaceAllString(out, `${1}***`)
	out = jsonSecretRe.ReplaceAllString(out, `${1}***${2}`)
	out = cookieSecretRe.ReplaceAllString(out, `${1}***`)
	return out
}

// ScrubHeaders returns a copy of headers with Authorization and Cookie secrets redacted.
func ScrubHeaders(h map[string][]string) map[string][]string {
	if h == nil {
		return nil
	}
	out := make(map[string][]string, len(h))
	for k, vals := range h {
		lk := strings.ToLower(k)
		copied := make([]string, len(vals))
		for i, v := range vals {
			switch lk {
			case "authorization":
				copied[i] = Scrub(v)
			case "cookie", "set-cookie":
				copied[i] = Scrub(v)
			default:
				copied[i] = v
			}
		}
		out[k] = copied
	}
	return out
}
