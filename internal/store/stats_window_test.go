package store

import (
	"testing"
	"time"
)

func TestNormalizeStatsWindow(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantDur time.Duration
	}{
		{"24h", "24h", 24 * time.Hour},
		{"1d", "24h", 24 * time.Hour},
		{"7d", "7d", 7 * 24 * time.Hour},
		{"", "7d", 7 * 24 * time.Hour},
		{"30d", "30d", 30 * 24 * time.Hour},
		{"90d", "90d", 90 * 24 * time.Hour},
		{"1y", "1y", 365 * 24 * time.Hour},
		{"365d", "1y", 365 * 24 * time.Hour},
	}
	for _, tc := range cases {
		got, dur := normalizeStatsWindow(tc.in)
		if got != tc.want || dur != tc.wantDur {
			t.Fatalf("normalizeStatsWindow(%q) = %q,%v want %q,%v", tc.in, got, dur, tc.want, tc.wantDur)
		}
		if days := statsWindowDays(got); days <= 0 {
			t.Fatalf("statsWindowDays(%q) = %d", got, days)
		}
	}
	if statsWindowDays("90d") != 90 || statsWindowDays("1y") != 365 {
		t.Fatalf("unexpected day counts")
	}
}
