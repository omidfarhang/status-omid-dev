// Package version holds the shared build version for server and agent binaries.
package version

import (
	"strconv"
	"strings"
)

// Version is reported by agents on hello/heartbeat and used by main to detect
// outdated agents. Override via -ldflags "-X …/internal/version.Version=…".
var Version = "1.5.13"

// Normalize strips a leading "v" and lowercases for comparison.
func Normalize(v string) string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "v")
	v = strings.TrimPrefix(v, "V")
	return strings.ToLower(v)
}

// ImageTag is the GHCR tag operators should pull for this build.
// Release builds map to vX.Y.Z; CI channel builds keep beta/latest.
func ImageTag() string {
	v := strings.TrimSpace(Version)
	switch {
	case v == "" || v == "dev":
		return "latest"
	case v == "beta" || v == "latest":
		return v
	case strings.HasPrefix(v, "v") || strings.HasPrefix(v, "V"):
		return "v" + Normalize(v)
	default:
		return "v" + v
	}
}

// IsOutdated reports whether agentVersion is behind expected (main's Version).
// Unknown/builtin/dev agents are never flagged. Non-semver channels (e.g. beta)
// are outdated only when they differ from expected. Semver agents are outdated
// only when strictly older than expected.
func IsOutdated(agentVersion, expected string) bool {
	a := Normalize(agentVersion)
	e := Normalize(expected)
	if a == "" || e == "" || a == "builtin" || a == "dev" || e == "dev" {
		return false
	}
	if a == e {
		return false
	}
	if !isDottedNumeric(a) || !isDottedNumeric(e) {
		return true
	}
	return compareDotted(a, e) < 0
}

func isDottedNumeric(v string) bool {
	if v == "" {
		return false
	}
	for _, p := range strings.Split(v, ".") {
		if p == "" {
			return false
		}
		if _, err := strconv.Atoi(p); err != nil {
			return false
		}
	}
	return true
}

// compareDotted returns -1 if a<b, 0 if equal, 1 if a>b (numeric dotted parts).
func compareDotted(a, b string) int {
	ap := strings.Split(a, ".")
	bp := strings.Split(b, ".")
	n := len(ap)
	if len(bp) > n {
		n = len(bp)
	}
	for i := 0; i < n; i++ {
		var ai, bi int
		if i < len(ap) {
			ai, _ = strconv.Atoi(ap[i])
		}
		if i < len(bp) {
			bi, _ = strconv.Atoi(bp[i])
		}
		if ai < bi {
			return -1
		}
		if ai > bi {
			return 1
		}
	}
	return 0
}
