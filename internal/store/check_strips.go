package store

import (
	"context"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
)

// Admin check-list status strip windows (short-range mini graphs).
const (
	CheckListWindow60m = "60m"
	CheckListWindow6h  = "6h"
	CheckListWindow24h = "24h"
	CheckListWindow7d  = "7d"
	CheckListWindow30d = "30d"
)

// NormalizeCheckListWindow returns a known list-strip window label.
func NormalizeCheckListWindow(window string) string {
	switch window {
	case CheckListWindow6h, CheckListWindow24h, CheckListWindow7d, CheckListWindow30d:
		return window
	default:
		return CheckListWindow60m
	}
}

// ResolveCheckListStrip maps a list window to interval + time range.
// Ranges are bucket-aligned so emptyHistoryStrip yields an exact cell count
// that fits a mini strip (~24–60 cells): 60m→60×1m, 6h→24×15m, 24h→24×1h,
// 7d→28×6h, 30d→30×1d.
func ResolveCheckListStrip(window string, now time.Time) (interval, label string, start, end time.Time) {
	now = now.UTC()
	label = NormalizeCheckListWindow(window)
	switch label {
	case CheckListWindow6h:
		end = truncateBucket(now, models.StatusInterval15m)
		return models.StatusInterval15m, label, end.Add(-6 * time.Hour), end
	case CheckListWindow24h:
		end = truncateBucket(now, models.StatusInterval1h)
		return models.StatusInterval1h, label, end.Add(-24 * time.Hour), end
	case CheckListWindow7d:
		end = truncateBucket(now, models.StatusInterval6h)
		return models.StatusInterval6h, label, end.Add(-7 * 24 * time.Hour), end
	case CheckListWindow30d:
		dayEnd := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
		start = dayEnd.Add(-29 * 24 * time.Hour)
		return models.StatusInterval1d, label, start, dayEnd.Add(24 * time.Hour)
	default: // 60m
		end = truncateBucket(now, models.StatusInterval1m)
		return models.StatusInterval1m, CheckListWindow60m, end.Add(-60 * time.Minute), end
	}
}

// AttachCheckStatusStrips fills StatusStrip on each check for the given window.
func (s *Store) AttachCheckStatusStrips(ctx context.Context, checks []models.Check, window string, now time.Time) ([]models.Check, string, error) {
	if len(checks) == 0 {
		return checks, NormalizeCheckListWindow(window), nil
	}
	interval, label, start, end := ResolveCheckListStrip(window, now)
	ids := make([]int64, len(checks))
	for i, c := range checks {
		ids[i] = c.ID
	}
	strips, err := s.buildHistoryStrips(ctx, ids, interval, start, end, 0)
	if err != nil {
		return checks, label, err
	}
	for i := range checks {
		strip := strips[checks[i].ID]
		if strip == nil {
			strip = emptyHistoryStrip(interval, start, end)
		}
		checks[i].StatusStrip = strip
	}
	return checks, label, nil
}
