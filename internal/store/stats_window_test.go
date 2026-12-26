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
		{"1h", "1h", time.Hour},
		{"3h", "3h", 3 * time.Hour},
		{"6h", "6h", 6 * time.Hour},
		{"24h", "24h", 24 * time.Hour},
		{"1d", "1d", 24 * time.Hour},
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

func TestSeekCheckStatsRange(t *testing.T) {
	now := time.Date(2026, 3, 15, 12, 34, 56, 0, time.UTC)
	for _, window := range []string{"3h", "24h", "7d", "1y"} {
		_, start, end, bucket, err := resolveCheckStatsRange(CheckStatsOpts{Window: window}, now)
		if err != nil {
			t.Fatal(err)
		}
		label, previousStart, previousEnd, previousBucket, err := resolveCheckStatsRange(CheckStatsOpts{Window: window, End: start}, now)
		if err != nil || label != window || !previousEnd.Equal(start) || previousEnd.Sub(previousStart) != end.Sub(start) || previousBucket != bucket {
			t.Fatalf("%s: unexpected previous range %s → %s: %v", window, previousStart, previousEnd, err)
		}
	}
}

func TestResolveCheckStatsRange(t *testing.T) {
	now := time.Date(2026, 3, 15, 12, 34, 56, 0, time.UTC)

	label, start, end, bucket, err := resolveCheckStatsRange(CheckStatsOpts{Window: "1h"}, now)
	if err != nil || label != "1h" || bucket != time.Minute {
		t.Fatalf("1h: %v %q %v", err, label, bucket)
	}
	if int(end.Sub(start)/time.Minute) != 60 {
		t.Fatalf("1h span minutes=%v", end.Sub(start)/time.Minute)
	}

	label, start, end, bucket, err = resolveCheckStatsRange(CheckStatsOpts{Window: "6h"}, now)
	if err != nil || label != "6h" || bucket != time.Minute || int(end.Sub(start)/time.Minute) != 360 {
		t.Fatalf("6h: err=%v label=%s bucket=%v span=%v", err, label, bucket, end.Sub(start))
	}

	label, start, end, bucket, err = resolveCheckStatsRange(CheckStatsOpts{Window: "24h"}, now)
	if err != nil || label != "24h" || bucket != time.Hour || int(end.Sub(start)/time.Hour) != 24 {
		t.Fatalf("24h: err=%v label=%s bucket=%v span=%v", err, label, bucket, end.Sub(start))
	}

	from := now.Add(-90 * time.Minute)
	to := now.Add(-10 * time.Minute)
	label, start, end, bucket, err = resolveCheckStatsRange(CheckStatsOpts{From: from, To: to}, now)
	if err != nil || label != "custom" || bucket != time.Minute || !start.Equal(from) || !end.Equal(to) {
		t.Fatalf("custom: err=%v label=%s bucket=%v start=%v end=%v", err, label, bucket, start, end)
	}

	_, _, _, _, err = resolveCheckStatsRange(CheckStatsOpts{From: to, To: from}, now)
	if err == nil {
		t.Fatal("expected error for inverted custom range")
	}
}
