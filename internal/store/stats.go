package store

import (
	"context"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
)

func normalizeStatsWindow(window string) (string, time.Duration) {
	switch window {
	case "24h", "1d":
		return "24h", 24 * time.Hour
	case "30d":
		return "30d", 30 * 24 * time.Hour
	case "90d":
		return "90d", 90 * 24 * time.Hour
	case "1y", "365d":
		return "1y", 365 * 24 * time.Hour
	default:
		return "7d", 7 * 24 * time.Hour
	}
}

func statsWindowDays(window string) int {
	switch window {
	case "24h":
		return 1
	case "30d":
		return 30
	case "90d":
		return 90
	case "1y":
		return 365
	default:
		return 7
	}
}

// CheckStats returns uptime windows, history buckets, and latency samples for a check.
func (s *Store) CheckStats(ctx context.Context, checkID int64, now time.Time, window string) (*models.CheckStats, error) {
	windows := []struct {
		label string
		d     time.Duration
	}{
		{"24h", 24 * time.Hour},
		{"7d", 7 * 24 * time.Hour},
		{"30d", 30 * 24 * time.Hour},
		{"90d", 90 * 24 * time.Hour},
		{"1y", 365 * 24 * time.Hour},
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
		pct := 0.0
		if total > 0 {
			pct = float64(ok) / float64(total) * 100
		}
		stats.Uptime = append(stats.Uptime, models.UptimeWindow{
			Window:    w.label,
			UptimePct: pct,
			Total:     total,
			OK:        ok,
		})
	}

	hist, win, err := s.CheckHistory(ctx, checkID, window, now)
	if err != nil {
		return nil, err
	}
	stats.History = hist
	stats.HistoryWindow = win

	_, latencyDur := normalizeStatsWindow(win)
	since := now.Add(-latencyDur)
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

// CheckHistory returns uptime history buckets for a check over window (24h|7d|30d|90d|1y).
func (s *Store) CheckHistory(ctx context.Context, checkID int64, window string, now time.Time) ([]models.HistoryBucket, string, error) {
	window, _ = normalizeStatsWindow(window)
	now = now.UTC()

	if window == "24h" {
		return s.checkHistoryHourly(ctx, checkID, now)
	}

	days := statsWindowDays(window)
	start := now.Truncate(24 * time.Hour).Add(-time.Duration(days-1) * 24 * time.Hour)
	buckets := make([]models.HistoryBucket, days)
	for i := 0; i < days; i++ {
		day := start.Add(time.Duration(i) * 24 * time.Hour)
		buckets[i] = models.HistoryBucket{Bucket: day.Format("2006-01-02")}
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
		WHERE check_id = ? AND checked_at >= ? AND checked_at < ?
		GROUP BY day
	`, checkID, formatTime(start), formatTime(end))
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
		WHERE check_id = ? AND opened_at >= ? AND opened_at < ?
		GROUP BY day
	`, checkID, formatTime(start), formatTime(end))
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

func (s *Store) checkHistoryHourly(ctx context.Context, checkID int64, now time.Time) ([]models.HistoryBucket, string, error) {
	const hours = 24
	start := now.Truncate(time.Hour).Add(-time.Duration(hours-1) * time.Hour)
	buckets := make([]models.HistoryBucket, hours)
	index := map[string]int{}
	for i := 0; i < hours; i++ {
		h := start.Add(time.Duration(i) * time.Hour)
		label := h.Format("15:00")
		buckets[i] = models.HistoryBucket{Bucket: label}
		index[h.Format("2006-01-02T15")] = i
	}
	end := start.Add(time.Duration(hours) * time.Hour)

	rows, err := s.DB.QueryContext(ctx, `
		SELECT substr(checked_at, 1, 13) AS hour,
		       COUNT(*),
		       COALESCE(SUM(CASE WHEN ok = 1 THEN 1 ELSE 0 END), 0)
		FROM results
		WHERE check_id = ? AND checked_at >= ? AND checked_at < ?
		GROUP BY hour
	`, checkID, formatTime(start), formatTime(end))
	if err != nil {
		return nil, "24h", err
	}
	defer rows.Close()
	for rows.Next() {
		var hour string
		var total, ok int
		if err := rows.Scan(&hour, &total, &ok); err != nil {
			return nil, "24h", err
		}
		// hour is "YYYY-MM-DDTHH" from substr of RFC3339-ish timestamps
		key := hour
		if len(hour) >= 13 {
			key = hour[:13]
		}
		i, found := index[key]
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
		return nil, "24h", err
	}

	incRows, err := s.DB.QueryContext(ctx, `
		SELECT substr(opened_at, 1, 13) AS hour, COUNT(*)
		FROM incidents
		WHERE check_id = ? AND opened_at >= ? AND opened_at < ?
		GROUP BY hour
	`, checkID, formatTime(start), formatTime(end))
	if err != nil {
		return nil, "24h", err
	}
	defer incRows.Close()
	for incRows.Next() {
		var hour string
		var n int
		if err := incRows.Scan(&hour, &n); err != nil {
			return nil, "24h", err
		}
		key := hour
		if len(hour) >= 13 {
			key = hour[:13]
		}
		i, found := index[key]
		if !found {
			continue
		}
		buckets[i].IncidentsOpened = n
	}
	if err := incRows.Err(); err != nil {
		return nil, "24h", err
	}
	return buckets, "24h", nil
}

// OverviewHistory returns daily buckets of uptime and incidents for a window.
func (s *Store) OverviewHistory(ctx context.Context, window string, now time.Time) ([]models.HistoryBucket, string, error) {
	window, _ = normalizeStatsWindow(window)
	days := statsWindowDays(window)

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

// OverviewWithHistory builds overview including history for window (24h|7d|30d|90d|1y).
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
func (s *Store) attachCheckStats(ctx context.Context, detail *models.CheckDetail, window string) error {
	stats, err := s.CheckStats(ctx, detail.Check.ID, time.Now().UTC(), window)
	if err != nil {
		return err
	}
	detail.Stats = stats
	EnrichIncidents(detail.Incidents, time.Now().UTC())
	return nil
}
