package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
)

// PublicStatusOpts controls history resolution for the public payload.
type PublicStatusOpts struct {
	Interval string
	Window   string
	End      time.Time // zero = now
}

// GetStatusPageConfig returns title, blurb, ordered check IDs, and settings for the main status page.
func (s *Store) GetStatusPageConfig(ctx context.Context) (*models.StatusPageConfig, error) {
	var title, blurb, settingsRaw string
	err := s.DB.QueryRowContext(ctx, `SELECT title, blurb, settings_json FROM status_page WHERE id = 1`).Scan(&title, &blurb, &settingsRaw)
	if err != nil {
		if err == sql.ErrNoRows {
			return &models.StatusPageConfig{
				Title:    "Status",
				Blurb:    "",
				CheckIDs: []int64{},
				Settings: models.DefaultStatusPageSettings(),
			}, nil
		}
		return nil, err
	}
	ids, err := s.statusPageCheckIDs(ctx)
	if err != nil {
		return nil, err
	}
	if ids == nil {
		ids = []int64{}
	}
	settings, err := parseStatusPageSettingsJSON(settingsRaw, ids)
	if err != nil {
		settings = models.DefaultStatusPageSettings()
	}
	return &models.StatusPageConfig{Title: title, Blurb: blurb, CheckIDs: ids, Settings: settings}, nil
}

func parseStatusPageSettingsJSON(raw string, published []int64) (models.StatusPageSettings, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "{}" {
		return models.DefaultStatusPageSettings(), nil
	}
	var parsed models.StatusPageSettings
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return models.DefaultStatusPageSettings(), err
	}
	return NormalizeStatusPageSettings(parsed, published)
}

func (s *Store) statusPageCheckIDs(ctx context.Context) ([]int64, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT check_id FROM status_page_checks
		WHERE status_page_id = 1
		ORDER BY sort_order ASC, check_id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// UpdateStatusPageConfig sets title, blurb, settings, and the ordered list of visible checks.
func (s *Store) UpdateStatusPageConfig(ctx context.Context, cfg models.StatusPageConfig) (*models.StatusPageConfig, error) {
	title := strings.TrimSpace(cfg.Title)
	if title == "" {
		title = "Status"
	}
	blurb := cfg.Blurb

	seen := map[int64]struct{}{}
	checkIDs := make([]int64, 0, len(cfg.CheckIDs))
	for _, checkID := range cfg.CheckIDs {
		if checkID <= 0 {
			continue
		}
		if _, ok := seen[checkID]; ok {
			continue
		}
		seen[checkID] = struct{}{}
		checkIDs = append(checkIDs, checkID)
	}

	settings, err := NormalizeStatusPageSettings(cfg.Settings, checkIDs)
	if err != nil {
		return nil, err
	}
	settingsJSON, err := json.Marshal(settings)
	if err != nil {
		return nil, err
	}

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	_, err = tx.ExecContext(ctx, `
		INSERT INTO status_page (id, title, blurb, settings_json)
		VALUES (1, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			title = excluded.title,
			blurb = excluded.blurb,
			settings_json = excluded.settings_json
	`, title, blurb, string(settingsJSON))
	if err != nil {
		return nil, err
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM status_page_checks WHERE status_page_id = 1`); err != nil {
		return nil, err
	}

	order := 0
	for _, checkID := range checkIDs {
		var exists int
		err := tx.QueryRowContext(ctx, `SELECT 1 FROM checks WHERE id = ?`, checkID).Scan(&exists)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return nil, err
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO status_page_checks (status_page_id, check_id, sort_order)
			VALUES (1, ?, ?)
		`, checkID, order)
		if err != nil {
			return nil, err
		}
		order++
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetStatusPageConfig(ctx)
}

// PublicStatus builds the unauthenticated GitHub Status–like payload.
func (s *Store) PublicStatus(ctx context.Context, now time.Time) (*models.PublicStatus, error) {
	return s.PublicStatusWithOpts(ctx, now, PublicStatusOpts{})
}

// PublicStatusWithOpts builds the public payload for a specific history view.
func (s *Store) PublicStatusWithOpts(ctx context.Context, now time.Time, opts PublicStatusOpts) (*models.PublicStatus, error) {
	now = now.UTC()
	cfg, err := s.GetStatusPageConfig(ctx)
	if err != nil {
		return nil, err
	}

	retentionDays := s.RetentionDays(ctx, 30)
	interval, window, rangeStart, rangeEnd, err := ResolvePublicHistory(
		cfg.Settings, opts.Interval, opts.Window, opts.End, now, retentionDays,
	)
	if err != nil {
		return nil, err
	}

	out := &models.PublicStatus{
		Title:       cfg.Title,
		Blurb:       cfg.Blurb,
		Components:  []models.PublicComponent{},
		Incidents:   []models.PublicIncident{},
		Settings:    publicViewSettings(cfg.Settings),
		Interval:    interval,
		Window:      window,
		End:         rangeEnd,
		GeneratedAt: now,
	}

	checks, err := s.statusPageChecks(ctx, cfg.CheckIDs)
	if err != nil {
		return nil, err
	}

	groupByCheck := map[int64]models.StatusPageGroup{}
	compareAgents := map[int64]bool{}
	for _, g := range cfg.Settings.Groups {
		for _, cid := range g.CheckIDs {
			groupByCheck[cid] = g
			if g.CompareAgents {
				compareAgents[cid] = true
			}
		}
	}

	strips, err := s.buildHistoryStrips(ctx, cfg.CheckIDs, interval, rangeStart, rangeEnd, 0)
	if err != nil {
		return nil, err
	}

	for _, c := range checks {
		state := c.State
		if state != models.StateMaintenance {
			inWindow, err := s.IsCheckInMaintenanceWindow(ctx, c.ID, now)
			if err != nil {
				return nil, err
			}
			if inWindow {
				state = models.StateMaintenance
			}
		}
		comp := models.PublicComponent{
			ID:       c.ID,
			Name:     c.Name,
			State:    state,
			Status:   mapCheckStateToPublic(state),
			DayStrip: strips[c.ID],
		}
		if g, ok := groupByCheck[c.ID]; ok {
			comp.GroupID = g.ID
		}
		if comp.DayStrip == nil {
			comp.DayStrip = emptyHistoryStrip(interval, rangeStart, rangeEnd)
		}
		if compareAgents[c.ID] {
			agents, err := s.publicAgentViews(ctx, c.ID, interval, rangeStart, rangeEnd)
			if err != nil {
				return nil, err
			}
			if len(agents) >= 2 {
				comp.Agents = agents
			}
		}
		out.Components = append(out.Components, comp)
	}

	out.Overall, out.OverallLabel, out.Message = rollupOverall(out.Components)

	incs, err := s.publicIncidents(ctx, cfg.CheckIDs, 50)
	if err != nil {
		return nil, err
	}
	out.Incidents = incs

	sched, err := s.ListPublicScheduledMaintenance(ctx, cfg.CheckIDs, now, 14*24*time.Hour)
	if err != nil {
		return nil, err
	}
	out.ScheduledMaintenance = sched
	return out, nil
}

func (s *Store) publicAgentViews(
	ctx context.Context,
	checkID int64,
	interval string,
	rangeStart, rangeEnd time.Time,
) ([]models.PublicAgentView, error) {
	runtimes, err := s.ListRuntimesForCheck(ctx, checkID)
	if err != nil {
		return nil, err
	}
	// Also include assignees with no runtime yet.
	agentIDs, err := s.listAssignmentAgentIDs(ctx, checkID)
	if err != nil {
		return nil, err
	}
	byID := map[int64]models.CheckRuntime{}
	for _, rt := range runtimes {
		byID[rt.AgentID] = rt
	}
	names, err := s.agentNamesByID(ctx, agentIDs)
	if err != nil {
		return nil, err
	}

	out := make([]models.PublicAgentView, 0, len(agentIDs))
	for _, aid := range agentIDs {
		strips, err := s.buildHistoryStrips(ctx, []int64{checkID}, interval, rangeStart, rangeEnd, aid)
		if err != nil {
			return nil, err
		}
		rt, hasRT := byID[aid]
		state := models.StateUnknown
		if hasRT && rt.LastOK != nil {
			if *rt.LastOK {
				state = models.StateUp
				if rt.LastMessage != nil && strings.HasPrefix(strings.ToLower(strings.TrimSpace(*rt.LastMessage)), "ssl_warn") {
					state = models.StateWarn
				}
			} else {
				state = models.StateDown
			}
		}
		name := names[aid]
		if name == "" && hasRT {
			name = rt.AgentName
		}
		if name == "" {
			name = fmt.Sprintf("Agent %d", aid)
		}
		strip := strips[checkID]
		if strip == nil {
			strip = emptyHistoryStrip(interval, rangeStart, rangeEnd)
		}
		out = append(out, models.PublicAgentView{
			ID:       aid,
			Name:     name,
			State:    state,
			Status:   mapCheckStateToPublic(state),
			DayStrip: strip,
		})
	}
	return out, nil
}

func (s *Store) listAssignmentAgentIDs(ctx context.Context, checkID int64) ([]int64, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT agent_id FROM check_assignments WHERE check_id = ? ORDER BY agent_id
	`, checkID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Store) agentNamesByID(ctx context.Context, ids []int64) (map[int64]string, error) {
	out := map[int64]string{}
	if len(ids) == 0 {
		return out, nil
	}
	placeholders := make([]string, len(ids))
	args := make([]any, len(ids))
	for i, id := range ids {
		placeholders[i] = "?"
		args[i] = id
	}
	rows, err := s.DB.QueryContext(ctx, fmt.Sprintf(`
		SELECT id, name FROM agents WHERE id IN (%s)
	`, strings.Join(placeholders, ",")), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[id] = name
	}
	return out, rows.Err()
}

func (s *Store) statusPageChecks(ctx context.Context, ids []int64) ([]models.Check, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	placeholders := make([]string, len(ids))
	args := make([]any, len(ids))
	for i, id := range ids {
		placeholders[i] = "?"
		args[i] = id
	}
	orderParts := make([]string, len(ids))
	for i, id := range ids {
		orderParts[i] = fmt.Sprintf("WHEN %d THEN %d", id, i)
	}
	q := fmt.Sprintf(`
		SELECT id, name, type, config_json, interval_sec, timeout_ms, retries, fail_threshold,
		       mute_until, state, team_id, created_at
		FROM checks
		WHERE id IN (%s)
		ORDER BY CASE id %s ELSE 9999 END
	`, strings.Join(placeholders, ","), strings.Join(orderParts, " "))

	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Check
	for rows.Next() {
		c, err := scanCheck(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func mapCheckStateToPublic(state string) string {
	switch state {
	case models.StateUp:
		return models.PublicOperational
	case models.StateWarn:
		return models.PublicDegraded
	case models.StateDown:
		return models.PublicMajorOutage
	case models.StateMaintenance:
		return models.PublicMaintenance
	case models.StateUnknown:
		return models.PublicUnknown
	default:
		return models.PublicUnknown
	}
}

func rollupOverall(components []models.PublicComponent) (overall, label, message string) {
	if len(components) == 0 {
		return models.PublicUnknown, "No components configured", "Select checks on the admin status page to show them here."
	}
	var down, warn, unknown, maint int
	for _, c := range components {
		switch c.State {
		case models.StateDown:
			down++
		case models.StateWarn:
			warn++
		case models.StateUp:
		case models.StateMaintenance:
			maint++
		default:
			unknown++
		}
	}
	n := len(components)
	switch {
	case down == n:
		return models.PublicMajorOutage, "Major outage", "All monitored components are currently down."
	case down > 0:
		return models.PublicPartialOutage, "Partial outage", "Some components are experiencing issues."
	case warn > 0:
		return models.PublicDegraded, "Degraded", "Some components are in a warning state."
	case unknown > 0:
		return models.PublicDegraded, "Degraded", "Some components have unknown status."
	case maint == n:
		return models.PublicMaintenance, "Under maintenance", "All monitored components are under maintenance."
	case maint > 0:
		return models.PublicOperational, "All systems operational", "Some components are under scheduled maintenance."
	default:
		return models.PublicOperational, "All systems operational", ""
	}
}

type histAgg struct {
	total     int
	ok        int
	incidents int
}

func historyBucketDuration(interval string) time.Duration {
	switch interval {
	case models.StatusInterval1m, models.StatusIntervalRealtime:
		return time.Minute
	case models.StatusInterval1h:
		return time.Hour
	default:
		return 24 * time.Hour
	}
}

func truncateBucket(t time.Time, interval string) time.Time {
	t = t.UTC()
	switch interval {
	case models.StatusInterval1m, models.StatusIntervalRealtime:
		return t.Truncate(time.Minute)
	case models.StatusInterval1h:
		return t.Truncate(time.Hour)
	default:
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	}
}

func bucketKey(t time.Time, interval string) string {
	t = truncateBucket(t, interval)
	switch interval {
	case models.StatusInterval1d:
		return t.Format("2006-01-02")
	default:
		return t.Format(time.RFC3339)
	}
}

func emptyHistoryStrip(interval string, start, end time.Time) []models.PublicDayCell {
	dur := historyBucketDuration(interval)
	start = truncateBucket(start, interval)
	end = end.UTC()
	var out []models.PublicDayCell
	for t := start; t.Before(end); t = t.Add(dur) {
		out = append(out, models.PublicDayCell{
			Date:   bucketKey(t, interval),
			Status: models.DayNoData,
		})
		if len(out) >= 1000 {
			break
		}
	}
	if out == nil {
		out = []models.PublicDayCell{}
	}
	return out
}

// buildHistoryStrips aggregates results into history cells.
// If agentID > 0, only that agent's results are included (incidents still check-level for daily tint).
func (s *Store) buildHistoryStrips(
	ctx context.Context,
	checkIDs []int64,
	interval string,
	rangeStart, rangeEnd time.Time,
	agentID int64,
) (map[int64][]models.PublicDayCell, error) {
	out := make(map[int64][]models.PublicDayCell, len(checkIDs))
	for _, id := range checkIDs {
		out[id] = emptyHistoryStrip(interval, rangeStart, rangeEnd)
	}
	if len(checkIDs) == 0 {
		return out, nil
	}

	index := map[int64]map[string]int{}
	for _, id := range checkIDs {
		index[id] = map[string]int{}
		for i, cell := range out[id] {
			index[id][cell.Date] = i
		}
	}

	aggs := map[int64]map[string]*histAgg{}
	for _, id := range checkIDs {
		aggs[id] = map[string]*histAgg{}
	}

	placeholders := make([]string, len(checkIDs))
	args := make([]any, 0, len(checkIDs)+3)
	for i, id := range checkIDs {
		placeholders[i] = "?"
		args = append(args, id)
	}
	args = append(args, formatTime(rangeStart), formatTime(rangeEnd))
	inClause := strings.Join(placeholders, ",")

	agentFilter := ""
	if agentID > 0 {
		agentFilter = " AND agent_id = ?"
		args = append(args, agentID)
	}

	var bucketExpr string
	switch interval {
	case models.StatusInterval1m, models.StatusIntervalRealtime:
		// YYYY-MM-DDTHH:MM → rebuild as RFC3339 minute key in Go after scan.
		bucketExpr = "substr(checked_at, 1, 16)"
	case models.StatusInterval1h:
		bucketExpr = "substr(checked_at, 1, 13)"
	default:
		bucketExpr = "substr(checked_at, 1, 10)"
	}

	rows, err := s.DB.QueryContext(ctx, fmt.Sprintf(`
		SELECT check_id, %s AS bucket,
		       COUNT(*), COALESCE(SUM(CASE WHEN ok = 1 THEN 1 ELSE 0 END), 0)
		FROM results
		WHERE check_id IN (%s) AND checked_at >= ? AND checked_at < ?%s
		GROUP BY check_id, bucket
	`, bucketExpr, inClause, agentFilter), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var checkID int64
		var bucket string
		var total, ok int
		if err := rows.Scan(&checkID, &bucket, &total, &ok); err != nil {
			return nil, err
		}
		key := normalizeBucketKey(bucket, interval)
		m := aggs[checkID]
		if m == nil {
			continue
		}
		a := m[key]
		if a == nil {
			a = &histAgg{}
			m[key] = a
		}
		a.total = total
		a.ok = ok
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Incidents: apply only for rolled-up strips (agentID == 0).
	if agentID == 0 {
		incArgs := make([]any, 0, len(checkIDs)+2)
		for _, id := range checkIDs {
			incArgs = append(incArgs, id)
		}
		incArgs = append(incArgs, formatTime(rangeEnd), formatTime(rangeStart))
		incRows, err := s.DB.QueryContext(ctx, fmt.Sprintf(`
			SELECT check_id, opened_at, resolved_at
			FROM incidents
			WHERE check_id IN (%s)
			  AND opened_at < ?
			  AND (resolved_at IS NULL OR resolved_at >= ?)
		`, inClause), incArgs...)
		if err != nil {
			return nil, err
		}
		defer incRows.Close()
		bucketDur := historyBucketDuration(interval)
		for incRows.Next() {
			var checkID int64
			var openedStr string
			var resolvedNS sql.NullString
			if err := incRows.Scan(&checkID, &openedStr, &resolvedNS); err != nil {
				return nil, err
			}
			opened, err := parseTime(openedStr)
			if err != nil {
				return nil, err
			}
			resolved := rangeEnd
			if resolvedNS.Valid && resolvedNS.String != "" {
				t, err := parseTime(resolvedNS.String)
				if err != nil {
					return nil, err
				}
				resolved = t
			}
			m := aggs[checkID]
			if m == nil {
				continue
			}
			day := truncateBucket(opened, interval)
			if day.Before(truncateBucket(rangeStart, interval)) {
				day = truncateBucket(rangeStart, interval)
			}
			last := truncateBucket(resolved, interval)
			maxLast := truncateBucket(rangeEnd.Add(-bucketDur), interval)
			if last.After(maxLast) {
				last = maxLast
			}
			for d := day; !d.After(last); d = d.Add(bucketDur) {
				key := bucketKey(d, interval)
				a := m[key]
				if a == nil {
					a = &histAgg{}
					m[key] = a
				}
				a.incidents++
			}
		}
		if err := incRows.Err(); err != nil {
			return nil, err
		}
	}

	for checkID, strip := range out {
		m := aggs[checkID]
		idx := index[checkID]
		for key, a := range m {
			i, ok := idx[key]
			if !ok {
				continue
			}
			if a.incidents > 0 {
				strip[i].Status = models.DayIncident
				strip[i].IncidentCount = a.incidents
			} else if a.total > 0 {
				strip[i].Status = models.DayOperational
			}
			if a.total > 0 {
				pct := float64(a.ok) / float64(a.total) * 100
				strip[i].UptimePct = &pct
				if a.incidents == 0 && pct < 99 {
					strip[i].Status = models.DayIncident
					if strip[i].IncidentCount == 0 {
						strip[i].IncidentCount = a.total - a.ok
					}
				}
			}
		}
		out[checkID] = strip
	}
	return out, nil
}

func normalizeBucketKey(raw, interval string) string {
	raw = strings.TrimSpace(raw)
	switch interval {
	case models.StatusInterval1d:
		if len(raw) >= 10 {
			return raw[:10]
		}
		return raw
	case models.StatusInterval1h:
		// substr gives "2006-01-02T15" → RFC3339 hour
		if len(raw) >= 13 {
			t, err := time.Parse("2006-01-02T15", raw[:13])
			if err == nil {
				return t.UTC().Format(time.RFC3339)
			}
		}
	case models.StatusInterval1m, models.StatusIntervalRealtime:
		if len(raw) >= 16 {
			t, err := time.Parse("2006-01-02T15:04", raw[:16])
			if err == nil {
				return t.UTC().Format(time.RFC3339)
			}
		}
	}
	if t, err := parseTime(raw); err == nil {
		return bucketKey(t, interval)
	}
	return raw
}

func (s *Store) publicIncidents(ctx context.Context, checkIDs []int64, limit int) ([]models.PublicIncident, error) {
	if len(checkIDs) == 0 {
		return []models.PublicIncident{}, nil
	}
	if limit <= 0 {
		limit = 50
	}
	placeholders := make([]string, len(checkIDs))
	args := make([]any, 0, len(checkIDs)+1)
	for i, id := range checkIDs {
		placeholders[i] = "?"
		args = append(args, id)
	}
	args = append(args, limit)

	rows, err := s.DB.QueryContext(ctx, fmt.Sprintf(`
		SELECT i.id, i.check_id, c.name, i.status, i.opened_at, i.resolved_at, i.summary
		FROM incidents i
		LEFT JOIN checks c ON c.id = i.check_id
		WHERE i.check_id IN (%s)
		ORDER BY i.opened_at DESC
		LIMIT ?
	`, strings.Join(placeholders, ",")), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	incs, err := scanIncidents(rows)
	if err != nil {
		return nil, err
	}

	out := make([]models.PublicIncident, 0, len(incs))
	for _, inc := range incs {
		updates, err := s.ListIncidentUpdates(ctx, inc.ID)
		if err != nil {
			return nil, err
		}
		if updates == nil {
			updates = []models.IncidentUpdate{}
		}
		out = append(out, models.PublicIncident{
			ID:         inc.ID,
			CheckID:    inc.CheckID,
			CheckName:  inc.CheckName,
			Status:     inc.Status,
			OpenedAt:   inc.OpenedAt,
			ResolvedAt: inc.ResolvedAt,
			Summary:    inc.Summary,
			Updates:    updates,
		})
	}
	return out, nil
}
