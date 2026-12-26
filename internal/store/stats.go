package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
)

// CheckStatsOpts selects history/latency range for check detail.
type CheckStatsOpts struct {
	Window string // 1h|3h|6h|24h|1d|7d|30d|90d|1y|custom
	End    time.Time
	From   time.Time // used when Window is custom (or when both From and To are set)
	To     time.Time
}

func normalizeStatsWindow(window string) (string, time.Duration) {
	switch window {
	case "1h":
		return "1h", time.Hour
	case "3h":
		return "3h", 3 * time.Hour
	case "6h":
		return "6h", 6 * time.Hour
	case "24h":
		return "24h", 24 * time.Hour
	case "1d":
		return "1d", 24 * time.Hour
	case "30d":
		return "30d", 30 * 24 * time.Hour
	case "90d":
		return "90d", 90 * 24 * time.Hour
	case "1y", "365d":
		return "1y", 365 * 24 * time.Hour
	case "7d":
		return "7d", 7 * 24 * time.Hour
	default:
		return "7d", 7 * 24 * time.Hour
	}
}

func statsWindowDays(window string) int {
	switch window {
	case "1h", "3h", "6h", "24h", "1d":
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

func resolveCheckStatsRange(opts CheckStatsOpts, now time.Time) (label string, start, end time.Time, bucket time.Duration, err error) {
	now = now.UTC()
	if !opts.From.IsZero() && !opts.To.IsZero() {
		start = opts.From.UTC()
		end = opts.To.UTC()
		if !end.After(start) {
			return "", time.Time{}, time.Time{}, 0, fmt.Errorf("to must be after from")
		}
		if end.After(now.Add(time.Minute)) {
			end = now
		}
		const maxCustom = 366 * 24 * time.Hour
		if end.Sub(start) > maxCustom {
			return "", time.Time{}, time.Time{}, 0, fmt.Errorf("custom range too large")
		}
		dur := end.Sub(start)
		switch {
		case dur <= 3*time.Hour:
			bucket = time.Minute
		case dur <= 48*time.Hour:
			bucket = time.Hour
		default:
			bucket = 24 * time.Hour
		}
		return "custom", start, end, bucket, nil
	}

	if !opts.End.IsZero() && opts.End.Before(now) {
		now = opts.End.UTC().Add(-time.Nanosecond)
	}
	label, duration := normalizeStatsWindow(opts.Window)
	switch label {
	case "1h", "3h", "6h":
		end = now.Truncate(time.Minute).Add(time.Minute)
		start = end.Add(-duration)
		return label, start, end, time.Minute, nil
	case "24h", "1d":
		end = now.Truncate(time.Hour).Add(time.Hour)
		start = end.Add(-24 * time.Hour)
		return label, start, end, time.Hour, nil
	default:
		days := statsWindowDays(label)
		dayEnd := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).Add(24 * time.Hour)
		start = dayEnd.Add(-time.Duration(days) * 24 * time.Hour)
		return label, start, dayEnd, 24 * time.Hour, nil
	}
}

func historySQLBucketExpr(bucket time.Duration) string {
	switch bucket {
	case time.Minute:
		return "substr(checked_at, 1, 16)"
	case time.Hour:
		return "substr(checked_at, 1, 13)"
	default:
		return "substr(checked_at, 1, 10)"
	}
}

func incidentSQLBucketExpr(bucket time.Duration) string {
	switch bucket {
	case time.Minute:
		return "substr(opened_at, 1, 16)"
	case time.Hour:
		return "substr(opened_at, 1, 13)"
	default:
		return "substr(opened_at, 1, 10)"
	}
}

func historyBucketKey(t time.Time, bucket time.Duration) string {
	t = t.UTC().Truncate(bucket)
	switch bucket {
	case time.Minute:
		return t.Format("2006-01-02T15:04")
	case time.Hour:
		return t.Format("2006-01-02T15")
	default:
		return t.Format("2006-01-02")
	}
}

func historyBucketLabel(t time.Time, bucket time.Duration, rangeStart, rangeEnd time.Time) string {
	t = t.UTC().Truncate(bucket)
	switch bucket {
	case time.Minute:
		if rangeEnd.Sub(rangeStart) > 24*time.Hour {
			return t.Format("01-02 15:04")
		}
		return t.Format("15:04")
	case time.Hour:
		if rangeEnd.Sub(rangeStart) > 24*time.Hour {
			return t.Format("01-02 15:00")
		}
		return t.Format("15:00")
	default:
		return t.Format("2006-01-02")
	}
}

func normalizeHistoryGroupKey(raw string, bucket time.Duration) string {
	raw = strings.TrimSpace(raw)
	switch bucket {
	case time.Minute:
		if len(raw) >= 16 {
			return raw[:16]
		}
	case time.Hour:
		if len(raw) >= 13 {
			return raw[:13]
		}
	default:
		if len(raw) >= 10 {
			return raw[:10]
		}
	}
	return raw
}

// CheckStats returns uptime windows, history buckets, and latency samples for a check.
func (s *Store) CheckStats(ctx context.Context, checkID int64, now time.Time, opts CheckStatsOpts) (*models.CheckStats, error) {
	now = now.UTC()
	windows := []struct {
		label string
		d     time.Duration
	}{
		{"1h", time.Hour},
		{"3h", 3 * time.Hour},
		{"6h", 6 * time.Hour},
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

	label, start, end, bucket, err := resolveCheckStatsRange(opts, now)
	if err != nil {
		return nil, err
	}
	hist, win, err := s.checkHistoryRange(ctx, checkID, start, end, bucket, label, 0)
	if err != nil {
		return nil, err
	}
	stats.History = hist
	stats.HistoryWindow = win
	stats.RangeStart = start
	stats.RangeEnd = end

	agentIDs, err := s.checkAgentIDs(ctx, checkID)
	if err != nil {
		return nil, err
	}
	if len(agentIDs) > 0 {
		names, err := s.agentNamesByID(ctx, agentIDs)
		if err != nil {
			return nil, err
		}
		stats.Locations = make([]models.CheckLocationStats, 0, len(agentIDs))
		for _, aid := range agentIDs {
			locHist, _, err := s.checkHistoryRange(ctx, checkID, start, end, bucket, label, aid)
			if err != nil {
				return nil, err
			}
			locLatency, err := s.checkLatencySamples(ctx, checkID, aid, start, end)
			if err != nil {
				return nil, err
			}
			name := names[aid]
			if name == "" {
				name = fmt.Sprintf("Agent %d", aid)
			}
			stats.Locations = append(stats.Locations, models.CheckLocationStats{
				AgentID:   aid,
				AgentName: name,
				History:   locHist,
				Latency:   locLatency,
			})
		}
	}

	avg, err := s.checkLatencyAverage(ctx, checkID, start, end, bucket)
	if err != nil {
		return nil, err
	}
	stats.Latency = avg
	return stats, nil
}

// checkLatencySamples returns result samples for one agent (for per-location latency charts).
// Long ranges can hold far more rows than the chart cap; samples are thinned evenly across the
// whole range so the series spans the selected window instead of stopping at the first 2,000 rows.
func (s *Store) checkLatencySamples(ctx context.Context, checkID, agentID int64, start, end time.Time) ([]models.LatencyPoint, error) {
	rows, err := s.DB.QueryContext(ctx, `
		WITH samples AS (
			SELECT checked_at, COALESCE(latency_ms, 0) AS latency_ms, ok, agent_id, COALESCE(message, '') AS message,
			       ROW_NUMBER() OVER (ORDER BY checked_at) AS rn,
			       COUNT(*) OVER () AS total
			FROM results
			WHERE check_id = ? AND agent_id = ? AND checked_at >= ? AND checked_at < ?
		)
		SELECT checked_at, latency_ms, ok, agent_id, message
		FROM samples
		WHERE (rn - 1) % ((total + 1999) / 2000) = 0
		ORDER BY checked_at ASC
	`, checkID, agentID, formatTime(start), formatTime(end))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.LatencyPoint{}
	for rows.Next() {
		var checked, message string
		var latency, okInt int
		var aid int64
		if err := rows.Scan(&checked, &latency, &okInt, &aid, &message); err != nil {
			return nil, err
		}
		t, err := parseTime(checked)
		if err != nil {
			return nil, err
		}
		out = append(out, models.LatencyPoint{
			CheckedAt: t,
			LatencyMs: latency,
			OK:        okInt == 1,
			AgentID:   aid,
			Message:   message,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// checkLatencyAverage returns bucketed mean latency of ok samples across all agents.
func (s *Store) checkLatencyAverage(ctx context.Context, checkID int64, start, end time.Time, bucket time.Duration) ([]models.LatencyPoint, error) {
	rows, err := s.DB.QueryContext(ctx, fmt.Sprintf(`
		SELECT %s AS bucket, CAST(AVG(COALESCE(latency_ms, 0)) AS INTEGER)
		FROM results
		WHERE check_id = ? AND checked_at >= ? AND checked_at < ? AND ok = 1
		GROUP BY bucket
		ORDER BY bucket ASC
		LIMIT 2000
	`, historySQLBucketExpr(bucket)), checkID, formatTime(start), formatTime(end))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.LatencyPoint{}
	for rows.Next() {
		var raw string
		var avgMs int
		if err := rows.Scan(&raw, &avgMs); err != nil {
			return nil, err
		}
		key := normalizeHistoryGroupKey(raw, bucket)
		t, err := parseLatencyBucketTime(key, bucket)
		if err != nil {
			return nil, err
		}
		out = append(out, models.LatencyPoint{
			CheckedAt: t,
			LatencyMs: avgMs,
			OK:        true,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func parseLatencyBucketTime(key string, bucket time.Duration) (time.Time, error) {
	switch bucket {
	case time.Minute:
		return time.ParseInLocation("2006-01-02T15:04", key, time.UTC)
	case time.Hour:
		return time.ParseInLocation("2006-01-02T15", key, time.UTC)
	default:
		return time.ParseInLocation("2006-01-02", key, time.UTC)
	}
}

// CheckHistory returns uptime history buckets for a check over a preset window.
func (s *Store) CheckHistory(ctx context.Context, checkID int64, window string, now time.Time) ([]models.HistoryBucket, string, error) {
	label, start, end, bucket, err := resolveCheckStatsRange(CheckStatsOpts{Window: window}, now)
	if err != nil {
		return nil, window, err
	}
	return s.checkHistoryRange(ctx, checkID, start, end, bucket, label, 0)
}

// checkHistoryRange aggregates results into history buckets.
// If agentID > 0, only that agent's results are included (incidents stay check-level).
func (s *Store) checkHistoryRange(
	ctx context.Context,
	checkID int64,
	start, end time.Time,
	bucket time.Duration,
	label string,
	agentID int64,
) ([]models.HistoryBucket, string, error) {
	start = start.UTC().Truncate(bucket)
	end = end.UTC()
	if !end.After(start) {
		return []models.HistoryBucket{}, label, nil
	}

	var buckets []models.HistoryBucket
	index := map[string]int{}
	for t := start; t.Before(end); t = t.Add(bucket) {
		key := historyBucketKey(t, bucket)
		buckets = append(buckets, models.HistoryBucket{
			Bucket: historyBucketLabel(t, bucket, start, end),
		})
		index[key] = len(buckets) - 1
		if len(buckets) >= 2000 {
			break
		}
	}

	resultSQL := fmt.Sprintf(`
		SELECT %s AS bucket,
		       COUNT(*),
		       COALESCE(SUM(CASE WHEN ok = 1 THEN 1 ELSE 0 END), 0)
		FROM results
		WHERE check_id = ? AND checked_at >= ? AND checked_at < ?
	`, historySQLBucketExpr(bucket))
	resultArgs := []any{checkID, formatTime(start), formatTime(end)}
	if agentID > 0 {
		resultSQL += ` AND agent_id = ?`
		resultArgs = append(resultArgs, agentID)
	}
	resultSQL += ` GROUP BY bucket`

	rows, err := s.DB.QueryContext(ctx, resultSQL, resultArgs...)
	if err != nil {
		return nil, label, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw string
		var total, ok int
		if err := rows.Scan(&raw, &total, &ok); err != nil {
			return nil, label, err
		}
		i, found := index[normalizeHistoryGroupKey(raw, bucket)]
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
		return nil, label, err
	}

	// Incidents are check-level; only attach to the aggregated (all-agents) series.
	if agentID == 0 {
		incRows, err := s.DB.QueryContext(ctx, fmt.Sprintf(`
			SELECT %s AS bucket, COUNT(*)
			FROM incidents
			WHERE check_id = ? AND opened_at >= ? AND opened_at < ?
			GROUP BY bucket
		`, incidentSQLBucketExpr(bucket)), checkID, formatTime(start), formatTime(end))
		if err != nil {
			return nil, label, err
		}
		defer incRows.Close()
		for incRows.Next() {
			var raw string
			var n int
			if err := incRows.Scan(&raw, &n); err != nil {
				return nil, label, err
			}
			i, found := index[normalizeHistoryGroupKey(raw, bucket)]
			if !found {
				continue
			}
			buckets[i].IncidentsOpened = n
		}
		if err := incRows.Err(); err != nil {
			return nil, label, err
		}
	}
	return buckets, label, nil
}

// OverviewHistory returns daily buckets of uptime and incidents for a window.
// When checkIDs is non-nil, only those checks are included (empty = no data).
func (s *Store) OverviewHistory(ctx context.Context, window string, now time.Time) ([]models.HistoryBucket, string, error) {
	return s.OverviewHistoryForChecks(ctx, window, now, nil)
}

// OverviewHistoryForChecks is like OverviewHistory but optionally scoped to checkIDs.
// nil checkIDs = all checks; non-nil empty = empty buckets (no matching checks).
func (s *Store) OverviewHistoryForChecks(ctx context.Context, window string, now time.Time, checkIDs []int64) ([]models.HistoryBucket, string, error) {
	window, _ = normalizeStatsWindow(window)
	days := statsWindowDays(window)
	// Short presets are check-detail only; overview always uses calendar days.
	if days < 1 {
		days = 1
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

	if checkIDs != nil && len(checkIDs) == 0 {
		return buckets, window, nil
	}

	end := start.Add(time.Duration(days) * 24 * time.Hour)
	resultQ := `
		SELECT substr(checked_at, 1, 10) AS day,
		       COUNT(*),
		       COALESCE(SUM(CASE WHEN ok = 1 THEN 1 ELSE 0 END), 0)
		FROM results
		WHERE checked_at >= ? AND checked_at < ?`
	resultArgs := []any{formatTime(start), formatTime(end)}
	if checkIDs != nil {
		placeholders := make([]string, len(checkIDs))
		for i, id := range checkIDs {
			placeholders[i] = "?"
			resultArgs = append(resultArgs, id)
		}
		resultQ += ` AND check_id IN (` + strings.Join(placeholders, ",") + `)`
	}
	resultQ += ` GROUP BY day`

	rows, err := s.DB.QueryContext(ctx, resultQ, resultArgs...)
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

	incQ := `
		SELECT substr(opened_at, 1, 10) AS day, COUNT(*)
		FROM incidents
		WHERE opened_at >= ? AND opened_at < ?`
	incArgs := []any{formatTime(start), formatTime(end)}
	if checkIDs != nil {
		placeholders := make([]string, len(checkIDs))
		for i, id := range checkIDs {
			placeholders[i] = "?"
			incArgs = append(incArgs, id)
		}
		incQ += ` AND check_id IN (` + strings.Join(placeholders, ",") + `)`
	}
	incQ += ` GROUP BY day`

	incRows, err := s.DB.QueryContext(ctx, incQ, incArgs...)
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
func (s *Store) attachCheckStats(ctx context.Context, detail *models.CheckDetail, opts CheckStatsOpts) error {
	stats, err := s.CheckStats(ctx, detail.Check.ID, time.Now().UTC(), opts)
	if err != nil {
		return err
	}
	detail.Stats = stats
	EnrichIncidents(detail.Incidents, time.Now().UTC())
	return nil
}
