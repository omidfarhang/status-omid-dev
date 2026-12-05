package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
	mainstore "github.com/omidfarhang/status-omid-dev/internal/store"
)

// PublicStatusOpts mirrors main public history query options.
type PublicStatusOpts struct {
	Interval string
	Window   string
	End      time.Time
}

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
	return s.PublicStatusWithOpts(ctx, now, PublicStatusOpts{})
}

// PublicStatusWithOpts builds the agent public payload for a specific history view.
func (s *Store) PublicStatusWithOpts(ctx context.Context, now time.Time, opts PublicStatusOpts) (*models.PublicStatus, error) {
	now = now.UTC()
	cfg, err := s.StatusPageConfig(ctx)
	if err != nil {
		return nil, err
	}
	_ = mainstore.NormalizeAgentHistorySettings(&cfg)

	settings := models.StatusPageSettings{
		RefreshIntervalSec: cfg.RefreshIntervalSec,
		DefaultInterval:    cfg.DefaultInterval,
		AllowedIntervals:   cfg.AllowedIntervals,
		DefaultWindow:      cfg.DefaultWindow,
		AllowedWindows:     cfg.AllowedWindows,
		Groups:             []models.StatusPageGroup{},
	}
	settings, err = mainstore.NormalizeStatusPageSettings(settings, nil)
	if err != nil {
		return nil, err
	}

	retentionDays := 30
	interval, window, rangeStart, rangeEnd, err := mainstore.ResolvePublicHistory(
		settings, opts.Interval, opts.Window, opts.End, now, retentionDays,
	)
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
		comp, err := s.publicComponent(ctx, c, now, interval, rangeStart, rangeEnd)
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

	locName := cfg.BrandName
	if locName == "" {
		locName = "Local"
	}
	locations := buildLocalLocations(locName, components)

	return &models.PublicStatus{
		Title:        cfg.Title,
		Blurb:        cfg.Blurb,
		BrandName:    cfg.BrandName,
		LogoURL:      cfg.LogoURL,
		FaviconURL:   cfg.FaviconURL,
		Overall:      overall,
		OverallLabel: label,
		Components:   components,
		Locations:    locations,
		Incidents:    []models.PublicIncident{},
		Message:      message,
		Settings: models.PublicStatusViewSettings{
			RefreshIntervalSec: settings.RefreshIntervalSec,
			DefaultInterval:    settings.DefaultInterval,
			AllowedIntervals:   settings.AllowedIntervals,
			DefaultWindow:      settings.DefaultWindow,
			AllowedWindows:     settings.AllowedWindows,
			Groups:             []models.StatusPageGroup{},
			RetentionDays:      retentionDays,
		},
		Interval:    interval,
		Window:      window,
		End:         rangeEnd,
		GeneratedAt: now,
	}, nil
}

func buildLocalLocations(name string, components []models.PublicComponent) []models.PublicLocation {
	if len(components) == 0 {
		return []models.PublicLocation{}
	}
	checks := make([]models.PublicLocationCheck, 0, len(components))
	var down, warn, unknown, maint, up int
	for _, c := range components {
		checks = append(checks, models.PublicLocationCheck{
			ID:       c.ID,
			Name:     c.Name,
			Status:   c.Status,
			State:    c.State,
			DayStrip: c.DayStrip,
		})
		switch c.State {
		case models.StateDown:
			down++
		case models.StateWarn:
			warn++
		case models.StateUp:
			up++
		case models.StateMaintenance:
			maint++
		default:
			unknown++
		}
	}
	state := models.StateUp
	switch {
	case down > 0:
		state = models.StateDown
	case warn > 0:
		state = models.StateWarn
	case unknown > 0 && up == 0 && maint == 0:
		state = models.StateUnknown
	case unknown > 0:
		state = models.StateWarn
	case maint == len(components):
		state = models.StateMaintenance
	}
	status := models.PublicOperational
	switch state {
	case models.StateDown:
		status = models.PublicMajorOutage
	case models.StateWarn:
		status = models.PublicDegraded
	case models.StateUnknown:
		status = models.PublicUnknown
	case models.StateMaintenance:
		status = models.PublicMaintenance
	}
	return []models.PublicLocation{{
		ID:     1,
		Name:   name,
		Status: status,
		State:  state,
		Checks: checks,
	}}
}

func (s *Store) publicComponent(
	ctx context.Context,
	c models.Check,
	now time.Time,
	interval string,
	rangeStart, rangeEnd time.Time,
) (models.PublicComponent, error) {
	latest, err := s.LatestResult(ctx, c.ID)
	if err != nil {
		return models.PublicComponent{}, err
	}
	status, state := localComponentStatus(latest, c)
	strip, err := s.historyStrip(ctx, c.ID, interval, rangeStart, rangeEnd)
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

const historyStripCellCap = 2200

func historyBucketDuration(interval string) time.Duration {
	switch interval {
	case models.StatusInterval1m, models.StatusIntervalRealtime:
		return time.Minute
	case models.StatusInterval5m:
		return 5 * time.Minute
	case models.StatusInterval15m:
		return 15 * time.Minute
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
	case models.StatusInterval5m:
		t = t.Truncate(time.Minute)
		return t.Add(-time.Duration(t.Minute()%5) * time.Minute)
	case models.StatusInterval15m:
		t = t.Truncate(time.Minute)
		return t.Add(-time.Duration(t.Minute()%15) * time.Minute)
	case models.StatusInterval1h:
		return t.Truncate(time.Hour)
	default:
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	}
}

func bucketKey(t time.Time, interval string) string {
	t = truncateBucket(t, interval)
	if interval == models.StatusInterval1d {
		return t.Format("2006-01-02")
	}
	return t.Format(time.RFC3339)
}

func (s *Store) historyStrip(
	ctx context.Context,
	checkID int64,
	interval string,
	rangeStart, rangeEnd time.Time,
) ([]models.PublicDayCell, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT checked_at, ok FROM results
		WHERE check_id = ? AND checked_at >= ? AND checked_at < ?
		ORDER BY checked_at ASC
	`, checkID, rangeStart.Format(time.RFC3339Nano), rangeEnd.Format(time.RFC3339Nano))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type agg struct {
		total int
		ok    int
		fail  int
	}
	byBucket := map[string]*agg{}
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
		key := bucketKey(t, interval)
		a := byBucket[key]
		if a == nil {
			a = &agg{}
			byBucket[key] = a
		}
		a.total++
		if okInt == 1 {
			a.ok++
		} else {
			a.fail++
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	dur := historyBucketDuration(interval)
	start := truncateBucket(rangeStart, interval)
	out := make([]models.PublicDayCell, 0, 128)
	for t := start; t.Before(rangeEnd); t = t.Add(dur) {
		key := bucketKey(t, interval)
		cell := models.PublicDayCell{Date: key, Status: models.DayNoData}
		if a := byBucket[key]; a != nil && a.total > 0 {
			pct := float64(a.ok) / float64(a.total) * 100
			cell.UptimePct = &pct
			if a.fail > 0 {
				cell.Status = models.DayIncident
				cell.IncidentCount = a.fail
			} else {
				cell.Status = models.DayOperational
			}
		}
		out = append(out, cell)
		if len(out) >= historyStripCellCap {
			break
		}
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
