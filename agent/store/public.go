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

// LatestResult returns the most recent result for a check, if any.
func (s *Store) LatestResult(ctx context.Context, checkID int64) (*Result, error) {
	row := s.DB.QueryRowContext(ctx, `
		SELECT id, check_id, ok, latency_ms, message, checked_at, acked, created_at
		FROM results
		WHERE check_id = ?
		ORDER BY checked_at DESC
		LIMIT 1
	`, checkID)
	r, err := scanResult(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// PublicStatus builds a scaled-down public status payload from the agent-local database.
func (s *Store) PublicStatus(ctx context.Context, now time.Time) (*models.PublicStatus, error) {
	cfg, err := s.StatusPageConfig(ctx)
	if err != nil {
		return nil, err
	}
	checks, err := s.ListChecks(ctx)
	if err != nil {
		return nil, err
	}
	byID := map[int64]models.Check{}
	for _, c := range checks {
		byID[c.ID] = c
	}

	visibleIDs := cfg.CheckIDs
	if len(visibleIDs) == 0 {
		// No selection → show all assigned checks.
		visibleIDs = make([]int64, 0, len(checks))
		for _, c := range checks {
			visibleIDs = append(visibleIDs, c.ID)
		}
	}

	components := make([]models.PublicComponent, 0, len(visibleIDs))
	for _, id := range visibleIDs {
		c, ok := byID[id]
		if !ok {
			continue
		}
		comp, err := s.publicComponent(ctx, c, now)
		if err != nil {
			return nil, err
		}
		components = append(components, comp)
	}
	if components == nil {
		components = []models.PublicComponent{}
	}

	overall, label, message := rollupLocalOverall(components)
	if len(components) == 0 {
		message = "No checks are published on this agent status page yet."
	}

	return &models.PublicStatus{
		Title:        cfg.Title,
		Blurb:        cfg.Blurb,
		Overall:      overall,
		OverallLabel: label,
		Components:   components,
		Incidents:    []models.PublicIncident{},
		Message:      message,
	}, nil
}

func (s *Store) publicComponent(ctx context.Context, c models.Check, now time.Time) (models.PublicComponent, error) {
	latest, err := s.LatestResult(ctx, c.ID)
	if err != nil {
		return models.PublicComponent{}, err
	}
	status, state := localComponentStatus(latest, c)
	strip, err := s.dayStrip(ctx, c.ID, now)
	if err != nil {
		return models.PublicComponent{}, err
	}
	return models.PublicComponent{
		ID:       c.ID,
		Name:     c.Name,
		Status:   status,
		State:    state,
		DayStrip: strip,
	}, nil
}

func localComponentStatus(latest *Result, c models.Check) (status, state string) {
	if c.MuteUntil != nil && c.MuteUntil.After(time.Now().UTC()) {
		return models.PublicMaintenance, models.StateMaintenance
	}
	if latest == nil {
		return models.PublicUnknown, models.StateUnknown
	}
	if latest.OK {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(latest.Message)), "ssl_warn") {
			return models.PublicDegraded, models.StateWarn
		}
		return models.PublicOperational, models.StateUp
	}
	return models.PublicMajorOutage, models.StateDown
}

func (s *Store) dayStrip(ctx context.Context, checkID int64, now time.Time) ([]models.PublicDayCell, error) {
	now = now.UTC()
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, -(publicDayStripDays - 1))
	rows, err := s.DB.QueryContext(ctx, `
		SELECT checked_at, ok FROM results
		WHERE check_id = ? AND checked_at >= ?
		ORDER BY checked_at ASC
	`, checkID, start.Format(time.RFC3339Nano))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type dayAgg struct {
		total int
		ok    int
		fail  int
	}
	byDay := map[string]*dayAgg{}
	for rows.Next() {
		var checked string
		var okInt int
		if err := rows.Scan(&checked, &okInt); err != nil {
			return nil, err
		}
		t, err := time.Parse(time.RFC3339Nano, checked)
		if err != nil {
			t, err = time.Parse(time.RFC3339, checked)
			if err != nil {
				continue
			}
		}
		day := t.UTC().Format("2006-01-02")
		agg := byDay[day]
		if agg == nil {
			agg = &dayAgg{}
			byDay[day] = agg
		}
		agg.total++
		if okInt == 1 {
			agg.ok++
		} else {
			agg.fail++
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	out := make([]models.PublicDayCell, 0, publicDayStripDays)
	for i := 0; i < publicDayStripDays; i++ {
		d := start.AddDate(0, 0, i)
		key := d.Format("2006-01-02")
		cell := models.PublicDayCell{Date: key, Status: models.DayNoData}
		if agg := byDay[key]; agg != nil && agg.total > 0 {
			pct := float64(agg.ok) / float64(agg.total) * 100
			cell.UptimePct = &pct
			if agg.fail > 0 {
				cell.Status = models.DayIncident
				cell.IncidentCount = agg.fail
			} else {
				cell.Status = models.DayOperational
			}
		}
		out = append(out, cell)
	}
	return out, nil
}

func rollupLocalOverall(components []models.PublicComponent) (overall, label, message string) {
	if len(components) == 0 {
		return models.PublicUnknown, "No components configured", ""
	}
	var down, degraded, maint, unknown, up int
	for _, c := range components {
		switch c.Status {
		case models.PublicMajorOutage, models.PublicPartialOutage:
			down++
		case models.PublicDegraded:
			degraded++
		case models.PublicMaintenance:
			maint++
		case models.PublicUnknown:
			unknown++
		default:
			up++
		}
	}
	switch {
	case down > 0 && down == len(components):
		return models.PublicMajorOutage, "Major outage", fmt.Sprintf("%d of %d components are down", down, len(components))
	case down > 0:
		return models.PublicPartialOutage, "Partial outage", fmt.Sprintf("%d of %d components are down", down, len(components))
	case degraded > 0:
		return models.PublicDegraded, "Degraded performance", ""
	case maint > 0 && up == 0 && unknown == 0:
		return models.PublicMaintenance, "Under maintenance", ""
	case unknown == len(components):
		return models.PublicUnknown, "Status unknown", ""
	default:
		return models.PublicOperational, "All systems operational", ""
	}
}
