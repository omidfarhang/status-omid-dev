package store

import (
	"testing"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
)

func TestResolveCheckListStrip(t *testing.T) {
	now := time.Date(2026, 3, 15, 12, 34, 56, 0, time.UTC)

	cases := []struct {
		in       string
		wantWin  string
		wantIv   string
		wantCells int
	}{
		{"", "60m", models.StatusInterval1m, 60},
		{"60m", "60m", models.StatusInterval1m, 60},
		{"nope", "60m", models.StatusInterval1m, 60},
		{"6h", "6h", models.StatusInterval1m, 360},
		{"24h", "24h", models.StatusInterval1h, 24},
		{"7d", "7d", models.StatusInterval1h, 168},
		{"30d", "30d", models.StatusInterval1d, 30},
	}
	for _, tc := range cases {
		iv, win, start, end := ResolveCheckListStrip(tc.in, now)
		if iv != tc.wantIv || win != tc.wantWin {
			t.Fatalf("ResolveCheckListStrip(%q) = %q,%q want %q,%q", tc.in, iv, win, tc.wantIv, tc.wantWin)
		}
		cells := emptyHistoryStrip(iv, start, end)
		if len(cells) != tc.wantCells {
			t.Fatalf("window %q cells=%d want %d (start=%v end=%v)", win, len(cells), tc.wantCells, start, end)
		}
	}
}
