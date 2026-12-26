package store

import (
	"testing"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
)

func TestNormalizeStatusPageSettingsDefaults(t *testing.T) {
	out, err := NormalizeStatusPageSettings(models.StatusPageSettings{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if out.RefreshIntervalSec != 30 || out.DefaultInterval != models.StatusInterval1d {
		t.Fatalf("unexpected defaults: %#v", out)
	}
	if len(out.AllowedIntervals) != 1 || out.AllowedIntervals[0] != models.StatusInterval1d {
		t.Fatalf("allowed intervals=%v", out.AllowedIntervals)
	}
}

func TestNormalizeStatusPageSettingsGroups(t *testing.T) {
	out, err := NormalizeStatusPageSettings(models.StatusPageSettings{
		RefreshIntervalSec: 15,
		DefaultInterval:    models.StatusInterval1h,
		AllowedIntervals:   []string{models.StatusInterval1h, models.StatusInterval1d, "nope"},
		DefaultWindow:      models.StatusWindow24h,
		AllowedWindows:     []string{models.StatusWindow24h, models.StatusWindow7d},
		Groups: []models.StatusPageGroup{
			{Name: "Edge", CheckIDs: []int64{1, 2, 2, 99}, CompareAgents: true},
			{Name: "Edge", CheckIDs: []int64{3}},
		},
	}, []int64{1, 2, 3})
	if err != nil {
		t.Fatal(err)
	}
	if out.RefreshIntervalSec != 15 {
		t.Fatalf("refresh=%d", out.RefreshIntervalSec)
	}
	if len(out.Groups) != 2 {
		t.Fatalf("groups=%d", len(out.Groups))
	}
	if out.Groups[0].ID == "" || out.Groups[0].ID == out.Groups[1].ID {
		t.Fatalf("group ids=%q %q", out.Groups[0].ID, out.Groups[1].ID)
	}
	if len(out.Groups[0].CheckIDs) != 2 || out.Groups[0].CheckIDs[0] != 1 {
		t.Fatalf("group0 checks=%v", out.Groups[0].CheckIDs)
	}
	if !out.Groups[0].CompareAgents {
		t.Fatal("expected compare_agents")
	}
}

func TestResolvePublicHistoryThreeHours(t *testing.T) {
	settings := models.DefaultStatusPageSettings()
	settings.AllowedWindows = []string{"3h", "90d"}
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	interval, window, start, end, err := ResolvePublicHistory(settings, "", "3h", now.Add(-3*time.Hour), now, 30)
	if err != nil || interval != "3m" || window != "3h" || !start.Equal(now.Add(-6*time.Hour)) || !end.Equal(now.Add(-3*time.Hour)) {
		t.Fatalf("unexpected public range: %s %s %s → %s: %v", interval, window, start, end, err)
	}
	if cells := emptyHistoryStrip(interval, start, end); len(cells) != 60 {
		t.Fatalf("expected 60 cells, got %d", len(cells))
	}
}

func TestResolvePublicHistoryClampsDisallowed(t *testing.T) {
	settings := models.DefaultStatusPageSettings()
	settings.AllowedIntervals = []string{models.StatusInterval1d, models.StatusInterval1h}
	settings.DefaultInterval = models.StatusInterval1d
	settings.AllowedWindows = []string{models.StatusWindow90d, models.StatusWindow24h}
	settings.DefaultWindow = models.StatusWindow90d

	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	iv, win, start, end, err := ResolvePublicHistory(settings, "1m", "6h", time.Time{}, now, 30)
	if err != nil {
		t.Fatal(err)
	}
	if iv != models.StatusInterval1d {
		t.Fatalf("expected clamp to default interval, got %s", iv)
	}
	if win != models.StatusWindow90d {
		t.Fatalf("expected clamp to default window, got %s", win)
	}
	if end.Sub(start) < 89*24*time.Hour {
		t.Fatalf("unexpected range %s → %s", start, end)
	}
}

func TestResolvePublicHistoryHourlyWindow(t *testing.T) {
	settings := models.DefaultStatusPageSettings()
	settings.AllowedIntervals = []string{models.StatusInterval1h}
	settings.DefaultInterval = models.StatusInterval1h
	settings.AllowedWindows = []string{models.StatusWindow24h}
	settings.DefaultWindow = models.StatusWindow24h

	now := time.Date(2026, 6, 15, 12, 30, 0, 0, time.UTC)
	iv, win, start, end, err := ResolvePublicHistory(settings, models.StatusInterval1h, models.StatusWindow24h, time.Time{}, now, 30)
	if err != nil {
		t.Fatal(err)
	}
	if iv != models.StatusInterval1h || win != models.StatusWindow24h {
		t.Fatalf("iv=%s win=%s", iv, win)
	}
	if end.Sub(start) != 24*time.Hour {
		t.Fatalf("range=%s", end.Sub(start))
	}
}

func TestResolvePublicHistoryClampsWindowForFineInterval(t *testing.T) {
	settings := models.DefaultStatusPageSettings()
	settings.AllowedIntervals = []string{models.StatusInterval5m, models.StatusInterval1m}
	settings.DefaultInterval = models.StatusInterval5m
	settings.AllowedWindows = []string{models.StatusWindow1h, models.StatusWindow90d}
	settings.DefaultWindow = models.StatusWindow1h

	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	iv, win, start, end, err := ResolvePublicHistory(settings, models.StatusInterval1m, models.StatusWindow90d, time.Time{}, now, 90)
	if err != nil {
		t.Fatal(err)
	}
	if iv != models.StatusInterval1m {
		t.Fatalf("interval rewritten unexpectedly: %s", iv)
	}
	if win != models.StatusWindow24h {
		t.Fatalf("expected nearest max window 24h, got %s", win)
	}
	if end.Sub(start) != 24*time.Hour {
		t.Fatalf("range=%s", end.Sub(start))
	}
}

func TestNormalizeAcceptsNewIntervalsAndWindows(t *testing.T) {
	out, err := NormalizeStatusPageSettings(models.StatusPageSettings{
		DefaultInterval:  models.StatusInterval15m,
		AllowedIntervals: []string{models.StatusInterval5m, models.StatusInterval15m},
		DefaultWindow:    models.StatusWindow12h,
		AllowedWindows:   []string{models.StatusWindow1h, models.StatusWindow12h},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if out.DefaultInterval != models.StatusInterval15m || out.DefaultWindow != models.StatusWindow12h {
		t.Fatalf("got iv=%s win=%s", out.DefaultInterval, out.DefaultWindow)
	}
}

func TestNormalizeSortsIntervalsAndWindowsLogically(t *testing.T) {
	out, err := NormalizeStatusPageSettings(models.StatusPageSettings{
		DefaultInterval:  models.StatusInterval1d,
		AllowedIntervals: []string{models.StatusInterval1d, models.StatusInterval15m, "1m", "realtime", "5m"},
		DefaultWindow:    models.StatusWindow90d,
		AllowedWindows:   []string{models.StatusWindow90d, "12h", "1h", "7d", "24h"},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantIV := []string{"realtime", "1m", "5m", "15m", "1d"}
	wantWin := []string{"1h", "12h", "24h", "7d", "90d"}
	if len(out.AllowedIntervals) != len(wantIV) {
		t.Fatalf("intervals=%v", out.AllowedIntervals)
	}
	for i := range wantIV {
		if out.AllowedIntervals[i] != wantIV[i] {
			t.Fatalf("intervals=%v want %v", out.AllowedIntervals, wantIV)
		}
	}
	if len(out.AllowedWindows) != len(wantWin) {
		t.Fatalf("windows=%v", out.AllowedWindows)
	}
	for i := range wantWin {
		if out.AllowedWindows[i] != wantWin[i] {
			t.Fatalf("windows=%v want %v", out.AllowedWindows, wantWin)
		}
	}
}
