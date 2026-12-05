package version_test

import (
	"testing"

	"github.com/omidfarhang/status-omid-dev/internal/version"
)

func TestNormalize(t *testing.T) {
	if got := version.Normalize(" v1.5.2 "); got != "1.5.2" {
		t.Fatalf("Normalize = %q", got)
	}
}

func TestImageTag(t *testing.T) {
	orig := version.Version
	t.Cleanup(func() { version.Version = orig })

	cases := map[string]string{
		"1.5.2":  "v1.5.2",
		"v1.5.2": "v1.5.2",
		"beta":   "beta",
		"latest": "latest",
		"dev":    "latest",
		"":       "latest",
	}
	for in, want := range cases {
		version.Version = in
		if got := version.ImageTag(); got != want {
			t.Fatalf("ImageTag(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestIsOutdated(t *testing.T) {
	cases := []struct {
		agent, expected string
		want            bool
	}{
		{"1.4.0", "1.5.2", true},
		{"v1.4.0", "v1.5.2", true},
		{"1.5.2", "1.5.2", false},
		{"v1.5.2", "1.5.2", false},
		{"1.5.3", "1.5.2", false},
		{"beta", "beta", false},
		{"beta", "1.5.2", true},
		{"1.5.2", "beta", true},
		{"builtin", "1.5.2", false},
		{"dev", "1.5.2", false},
		{"", "1.5.2", false},
		{"1.5.2", "", false},
	}
	for _, tc := range cases {
		if got := version.IsOutdated(tc.agent, tc.expected); got != tc.want {
			t.Fatalf("IsOutdated(%q, %q) = %v, want %v", tc.agent, tc.expected, got, tc.want)
		}
	}
}
