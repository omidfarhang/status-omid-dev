package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
)

const publicDayStripDays = 90

// GetStatusPageConfig returns title, blurb, and ordered check IDs for the main status page.
func (s *Store) GetStatusPageConfig(ctx context.Context) (*models.StatusPageConfig, error) {
	var title, blurb string
	err := s.DB.QueryRowContext(ctx, `SELECT title, blurb FROM status_page WHERE id = 1`).Scan(&title, &blurb)
	if err != nil {
		if err == sql.ErrNoRows {
			return &models.StatusPageConfig{Title: "Status", Blurb: "", CheckIDs: []int64{}}, nil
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
	return &models.StatusPageConfig{Title: title, Blurb: blurb, CheckIDs: ids}, nil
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

// UpdateStatusPageConfig sets title, blurb, and the ordered list of visible checks.
func (s *Store) UpdateStatusPageConfig(ctx context.Context, cfg models.StatusPageConfig) (*models.StatusPageConfig, error) {
	title := strings.TrimSpace(cfg.Title)
	if title == "" {
		title = "Status"
	}
	blurb := cfg.Blurb
	if blurb == "" {
		blurb = ""
	}

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	_, err = tx.ExecContext(ctx, `
		INSERT INTO status_page (id, title, blurb, settings_json)
		VALUES (1, ?, ?, '{}')
		ON CONFLICT(id) DO UPDATE SET title = excluded.title, blurb = excluded.blurb
	`, title, blurb)
	if err != nil {
		return nil, err
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM status_page_checks WHERE status_page_id = 1`); err != nil {
		return nil, err
	}

	seen := map[int64]struct{}{}
	order := 0
	for _, checkID := range cfg.CheckIDs {
		if checkID <= 0 {
			continue
		}
		if _, ok := seen[checkID]; ok {
			continue
		}
		seen[checkID] = struct{}{}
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
	cfg, err := s.GetStatusPageConfig(ctx)
	if err != nil {
		return nil, err
	}

	out := &models.PublicStatus{
		Title:      cfg.Title,
		Blurb:      cfg.Blurb,
		Components: []models.PublicComponent{},
		Incidents:  []models.PublicIncident{},
	}

	checks, err := s.statusPageChecks(ctx, cfg.CheckIDs)
	if err != nil {
		return nil, err
	}

	strips, err := s.buildDayStrips(ctx, cfg.CheckIDs, now)
	if err != nil {
		return nil, err
	}

	for _, c := range checks {
		state := c.State
		// Overlay active scheduled windows even if the sweeper has not reevaluated yet.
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
		if comp.DayStrip == nil {
			comp.DayStrip = emptyDayStrip(now)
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
	// Preserve admin sort order via CASE ordering.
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
			// healthy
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

func emptyDayStrip(now time.Time) []models.PublicDayCell {
	start := now.UTC().Truncate(24 * time.Hour).Add(-time.Duration(publicDayStripDays-1) * 24 * time.Hour)
	out := make([]models.PublicDayCell, publicDayStripDays)
	for i := 0; i < publicDayStripDays; i++ {
		day := start.Add(time.Duration(i) * 24 * time.Hour)
		out[i] = models.PublicDayCell{
			Date:   day.Format("2006-01-02"),
			Status: models.DayNoData,
		}
	}
	return out
}

type dayAgg struct {
	total     int
	ok        int
	incidents int
}

func (s *Store) buildDayStrips(ctx context.Context, checkIDs []int64, now time.Time) (map[int64][]models.PublicDayCell, error) {
	out := make(map[int64][]models.PublicDayCell, len(checkIDs))
	for _, id := range checkIDs {
		out[id] = emptyDayStrip(now)
	}
	if len(checkIDs) == 0 {
		return out, nil
	}

	start := now.UTC().Truncate(24 * time.Hour).Add(-time.Duration(publicDayStripDays-1) * 24 * time.Hour)
	end := start.Add(time.Duration(publicDayStripDays) * 24 * time.Hour)

	index := map[string]int{}
	for i := 0; i < publicDayStripDays; i++ {
		day := start.Add(time.Duration(i) * 24 * time.Hour).Format("2006-01-02")
		index[day] = i
	}

	aggs := map[int64]map[string]*dayAgg{}
	for _, id := range checkIDs {
		aggs[id] = map[string]*dayAgg{}
	}

	placeholders := make([]string, len(checkIDs))
	args := make([]any, 0, len(checkIDs)+2)
	for i, id := range checkIDs {
		placeholders[i] = "?"
		args = append(args, id)
	}
	args = append(args, formatTime(start), formatTime(end))
	inClause := strings.Join(placeholders, ",")

	rows, err := s.DB.QueryContext(ctx, fmt.Sprintf(`
		SELECT check_id, substr(checked_at, 1, 10) AS day,
		       COUNT(*), COALESCE(SUM(CASE WHEN ok = 1 THEN 1 ELSE 0 END), 0)
		FROM results
		WHERE check_id IN (%s) AND checked_at >= ? AND checked_at < ?
		GROUP BY check_id, day
	`, inClause), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var checkID int64
		var day string
		var total, ok int
		if err := rows.Scan(&checkID, &day, &total, &ok); err != nil {
			return nil, err
		}
		m := aggs[checkID]
		if m == nil {
			continue
		}
		a := m[day]
		if a == nil {
			a = &dayAgg{}
			m[day] = a
		}
		a.total = total
		a.ok = ok
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Incidents overlapping the window — mark each overlapping calendar day.
	incArgs := make([]any, 0, len(checkIDs)+2)
	for _, id := range checkIDs {
		incArgs = append(incArgs, id)
	}
	incArgs = append(incArgs, formatTime(end), formatTime(start))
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
		resolved := end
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
		day := opened.UTC().Truncate(24 * time.Hour)
		if day.Before(start) {
			day = start
		}
		last := resolved.UTC().Truncate(24 * time.Hour)
		if last.After(end.Add(-24 * time.Hour)) {
			last = end.Add(-24 * time.Hour)
		}
		for d := day; !d.After(last); d = d.Add(24 * time.Hour) {
			key := d.Format("2006-01-02")
			a := m[key]
			if a == nil {
				a = &dayAgg{}
				m[key] = a
			}
			a.incidents++
		}
	}
	if err := incRows.Err(); err != nil {
		return nil, err
	}

	for checkID, strip := range out {
		m := aggs[checkID]
		for i := range strip {
			a := m[strip[i].Date]
			if a == nil {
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
				if a.incidents == 0 && pct < 100 {
					// Failures without an opened incident still tint as incident-ish.
					if pct < 99 {
						strip[i].Status = models.DayIncident
					}
				}
			}
		}
		out[checkID] = strip
	}
	return out, nil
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
