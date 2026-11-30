package store

import (
	"context"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
)

// CheckStats returns uptime windows and recent latency samples for a check.
func (s *Store) CheckStats(ctx context.Context, checkID int64, now time.Time) (*models.CheckStats, error) {
	windows := []struct {
		label string
		d     time.Duration
	}{
		{"24h", 24 * time.Hour},
		{"7d", 7 * 24 * time.Hour},
		{"30d", 30 * 24 * time.Hour},
	}
	stats := &models.CheckStats{
		Uptime:  make([]models.UptimeWindow, 0, len(windows)),
		Latency: []models.LatencyPoint{},
	}
	for _, w := range windows {
		since := now.Add(-w.d)
		var total, ok int
		err := s.DB.QueryRowContext(ctx, `
			SELECT COUNT(*), COALESCE(SUM(CASE WHEN ok = 1 THEN 1 ELSE 0 END), 0)
			FROM results
			WHERE check_id = ? AND checked_at >= ?
		`, checkID, formatTime(since)).Scan(&total, &ok)
		if err != nil {
			return nil, err
		}
		pct := 100.0
		if total > 0 {
			pct = float64(ok) / float64(total) * 100
		} else {
			pct = 0
		}
		stats.Uptime = append(stats.Uptime, models.UptimeWindow{
			Window:    w.label,
			UptimePct: pct,
			Total:     total,
			OK:        ok,
		})
	}

	// Latency sparkline: last ~200 samples in 7d (or fewer).
	since := now.Add(-7 * 24 * time.Hour)
	rows, err := s.DB.QueryContext(ctx, `
		SELECT checked_at, COALESCE(latency_ms, 0), ok, agent_id
		FROM results
		WHERE check_id = ? AND checked_at >= ?
		ORDER BY checked_at ASC
		LIMIT 500
	`, checkID, formatTime(since))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var checked string
		var latency, okInt int
		var agentID int64
		if err := rows.Scan(&checked, &latency, &okInt, &agentID); err != nil {
			return nil, err
		}
		t, err := parseTime(checked)
		if err != nil {
			return nil, err
		}
		stats.Latency = append(stats.Latency, models.LatencyPoint{
			CheckedAt: t,
			LatencyMs: latency,
			OK:        okInt == 1,
			AgentID:   agentID,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return stats, nil
}

// OverviewHistory returns daily buckets of uptime and incidents for a window.
func (s *Store) OverviewHistory(ctx context.Context, window string, now time.Time) ([]models.HistoryBucket, string, error) {
	days := 7
	switch window {
	case "24h", "1d":
		days = 1
		window = "24h"
	case "30d":
		days = 30
		window = "30d"
	default:
		days = 7
		window = "7d"
	}

	start := now.UTC().Truncate(24 * time.Hour).Add(-time.Duration(days-1) * 24 * time.Hour)
	buckets := make([]models.HistoryBucket, days)
	for i := 0; i < days; i++ {
		day := start.Add(time.Duration(i) * 24 * time.Hour)
		buckets[i] = models.HistoryBucket{
			Bucket: day.Format("2006-01-02"),
		}
	}
	index := map[string]int{}
	for i, b := range buckets {
		index[b.Bucket] = i
	}

	end := start.Add(time.Duration(days) * 24 * time.Hour)
	rows, err := s.DB.QueryContext(ctx, `
		SELECT substr(checked_at, 1, 10) AS day,
		       COUNT(*),
		       COALESCE(SUM(CASE WHEN ok = 1 THEN 1 ELSE 0 END), 0)
		FROM results
		WHERE checked_at >= ? AND checked_at < ?
		GROUP BY day
	`, formatTime(start), formatTime(end))
	if err != nil {
		return nil, window, err
	}
	defer rows.Close()
	for rows.Next() {
		var day string
		var total, ok int
		if err := rows.Scan(&day, &total, &ok); err != nil {
			return nil, window, err
		}
		i, found := index[day]
		if !found {
			continue
		}
		buckets[i].ResultTotal = total
		buckets[i].ResultOK = ok
		if total > 0 {
			buckets[i].UptimePct = float64(ok) / float64(total) * 100
		}
	}
	if err := rows.Err(); err != nil {
		return nil, window, err
	}

	incRows, err := s.DB.QueryContext(ctx, `
		SELECT substr(opened_at, 1, 10) AS day, COUNT(*)
		FROM incidents
		WHERE opened_at >= ? AND opened_at < ?
		GROUP BY day
	`, formatTime(start), formatTime(end))
	if err != nil {
		return nil, window, err
	}
	defer incRows.Close()
	for incRows.Next() {
		var day string
		var n int
		if err := incRows.Scan(&day, &n); err != nil {
			return nil, window, err
		}
		i, found := index[day]
		if !found {
			continue
		}
		buckets[i].IncidentsOpened = n
	}
	if err := incRows.Err(); err != nil {
		return nil, window, err
	}
	return buckets, window, nil
}

// OverviewWithHistory builds overview including history for window (24h|7d|30d).
func (s *Store) OverviewWithHistory(ctx context.Context, window string) (*models.Overview, error) {
	ov, err := s.Overview(ctx)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	EnrichIncidents(ov.RecentIncidents, now)
	hist, win, err := s.OverviewHistory(ctx, window, now)
	if err != nil {
		return nil, err
	}
	ov.History = hist
	ov.HistoryWindow = win
	return ov, nil
}

// Ensure GetCheckDetail can attach stats — helper used by API/store.
func (s *Store) attachCheckStats(ctx context.Context, detail *models.CheckDetail) error {
	stats, err := s.CheckStats(ctx, detail.Check.ID, time.Now().UTC())
	if err != nil {
		return err
	}
	detail.Stats = stats
	EnrichIncidents(detail.Incidents, time.Now().UTC())
	return nil
}
