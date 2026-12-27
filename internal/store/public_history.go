package store

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
)

const (
	PublicHistoryPageDays     = 7
	publicHistoryPreviewLimit = 3
)

type PublicHistoryOpts struct {
	Location   *time.Location
	Slug, Host string
	Date       time.Time
	Offset     int
	Preview    bool
}

type PublicHistoryEvent struct {
	Incident    *models.PublicIncident          `json:"incident,omitempty"`
	Maintenance *models.PublicMaintenanceWindow `json:"maintenance,omitempty"`
}

type PublicHistoryDay struct {
	Date   string               `json:"date"`
	Events []PublicHistoryEvent `json:"events"`
	Total  int                  `json:"total"`
}

type PublicHistory struct {
	Title                string                           `json:"title"`
	LogoURL              string                           `json:"logo_url"`
	FaviconURL           string                           `json:"favicon_url"`
	RefreshIntervalSec   int                              `json:"refresh_interval_sec"`
	TotalDays            int                              `json:"total_days"`
	Offset               int                              `json:"offset"`
	Days                 []PublicHistoryDay               `json:"days"`
	ActiveIncidents      []models.PublicIncident          `json:"active_incidents,omitempty"`
	ScheduledMaintenance []models.PublicMaintenanceWindow `json:"scheduled_maintenance,omitempty"`
}

type PublicIncidentPage struct {
	Title      string                `json:"title"`
	LogoURL    string                `json:"logo_url"`
	FaviconURL string                `json:"favicon_url"`
	Incident   models.PublicIncident `json:"incident"`
}

func (s *Store) ReadPublicIncident(ctx context.Context, slug, host string, id int64) (*PublicIncidentPage, error) {
	cfg, err := s.ResolvePublicStatusPage(ctx, slug, host)
	if err != nil {
		return nil, err
	}
	incident, err := s.GetIncident(ctx, id)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(cfg.CheckIDs, incident.CheckID) {
		return nil, ErrNotFound
	}
	detail, err := s.publicIncidentDetail(ctx, *incident)
	if err != nil {
		return nil, err
	}
	return &PublicIncidentPage{Title: cfg.Title, LogoURL: cfg.LogoURL, FaviconURL: cfg.FaviconURL, Incident: detail}, nil
}

func (s *Store) ReadPublicHistory(ctx context.Context, now time.Time, opts PublicHistoryOpts) (*PublicHistory, error) {
	cfg, err := s.ResolvePublicStatusPage(ctx, opts.Slug, opts.Host)
	if err != nil {
		return nil, err
	}
	if opts.Location == nil {
		opts.Location = time.UTC
	}
	today := calendarDay(now.In(opts.Location))
	out := &PublicHistory{
		Title: cfg.Title, LogoURL: cfg.LogoURL, FaviconURL: cfg.FaviconURL,
		RefreshIntervalSec: cfg.Settings.RefreshIntervalSec,
		TotalDays:          PublicHistoryPageDays, Days: []PublicHistoryDay{},
	}

	checks, err := s.statusPageChecks(ctx, cfg.CheckIDs)
	if err != nil {
		return nil, err
	}
	windows, err := s.listEnabledMaintenanceWindows(ctx)
	if err != nil {
		return nil, err
	}
	newest, count := today, PublicHistoryPageDays
	switch {
	case opts.Preview:
	case !opts.Date.IsZero():
		newest, count = opts.Date, 1
		if newest.After(today) {
			return out, nil
		}
	default:
		oldest, err := s.oldestPublicHistoryDate(ctx, today, checks, windows)
		if err != nil {
			return nil, err
		}
		totalDays := max(PublicHistoryPageDays, int((time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC).Unix()-time.Date(oldest.Year(), oldest.Month(), oldest.Day(), 0, 0, 0, 0, time.UTC).Unix())/86400)+1)
		out.TotalDays = totalDays
		out.Offset = min(opts.Offset, (totalDays-1)/PublicHistoryPageDays*PublicHistoryPageDays)
		newest = today.AddDate(0, 0, -out.Offset)
		count = min(count, totalDays-out.Offset)
	}

	start, end := newest.AddDate(0, 0, 1-count), newest.AddDate(0, 0, 1)
	scheduled, completed := publicMaintenanceOccurrences(windows, checks, now, start, end, opts.Preview, true)
	incidents, err := s.publicHistoryIncidents(ctx, cfg.CheckIDs, start, end, opts.Preview)
	if err != nil {
		return nil, err
	}
	out.ScheduledMaintenance = scheduled

	type entry struct {
		at          time.Time
		incident    *models.Incident
		maintenance *models.PublicMaintenanceWindow
	}
	days := make(map[string][]entry)
	active := make([]models.Incident, 0)
	for index := range incidents {
		incident := &incidents[index]
		if incident.Status == models.IncidentOpen {
			active = append(active, *incident)
		} else if incident.ResolvedAt != nil && !incident.ResolvedAt.After(now) {
			date := incident.ResolvedAt.In(opts.Location).Format(time.DateOnly)
			days[date] = append(days[date], entry{at: *incident.ResolvedAt, incident: incident})
		}
	}
	for index := range completed {
		window := &completed[index]
		date := window.EndsAt.In(opts.Location).Format(time.DateOnly)
		days[date] = append(days[date], entry{at: window.EndsAt, maintenance: window})
	}
	out.ActiveIncidents, err = s.publicIncidentDetails(ctx, active)
	if err != nil {
		return nil, err
	}
	for day := newest; !day.Before(start); day = day.AddDate(0, 0, -1) {
		date := day.Format(time.DateOnly)
		entries := days[date]
		sort.SliceStable(entries, func(left, right int) bool {
			return entries[left].at.After(entries[right].at)
		})
		result := PublicHistoryDay{Date: date, Total: len(entries), Events: []PublicHistoryEvent{}}
		if opts.Preview && len(entries) > publicHistoryPreviewLimit {
			entries = entries[:publicHistoryPreviewLimit]
		}
		for _, event := range entries {
			resultEvent := PublicHistoryEvent{Maintenance: event.maintenance}
			if event.incident != nil {
				incident, err := s.publicIncidentDetail(ctx, *event.incident)
				if err != nil {
					return nil, err
				}
				resultEvent.Incident = &incident
			}
			result.Events = append(result.Events, resultEvent)
		}
		out.Days = append(out.Days, result)
	}
	return out, nil
}

func (s *Store) oldestPublicHistoryDate(ctx context.Context, today time.Time, checks []models.Check, windows []models.MaintenanceWindow) (time.Time, error) {
	if len(checks) == 0 {
		return today, nil
	}
	ids := make([]int64, 0, len(checks))
	idSet := make(map[int64]struct{}, len(checks))
	args := make([]any, 0, len(checks))
	placeholders := make([]string, 0, len(checks))
	for _, check := range checks {
		ids = append(ids, check.ID)
		idSet[check.ID] = struct{}{}
		args = append(args, check.ID)
		placeholders = append(placeholders, "?")
	}
	var resolved sql.NullString
	if err := s.DB.QueryRowContext(ctx, fmt.Sprintf(`
		SELECT MIN(resolved_at) FROM incidents
		WHERE status = 'resolved' AND check_id IN (%s)
	`, strings.Join(placeholders, ",")), args...).Scan(&resolved); err != nil {
		return time.Time{}, err
	}
	oldest := today
	if resolved.Valid {
		at, err := parseTime(resolved.String)
		if err != nil {
			return time.Time{}, err
		}
		if at.Before(oldest) {
			oldest = at
		}
	}
	for _, window := range windows {
		if window.EndsAt.Before(oldest) && len(intersectCheckIDs(window.CheckIDs, idSet, ids)) > 0 {
			oldest = window.EndsAt
		}
	}
	return calendarDay(oldest.In(today.Location())), nil
}

func (s *Store) publicHistoryIncidents(ctx context.Context, checkIDs []int64, start, end time.Time, includeOpen bool) ([]models.Incident, error) {
	if len(checkIDs) == 0 {
		return nil, nil
	}
	args := make([]any, 0, len(checkIDs)+3)
	placeholders := make([]string, len(checkIDs))
	for index, id := range checkIDs {
		placeholders[index] = "?"
		args = append(args, id)
	}
	args = append(args, strings.TrimSuffix(formatTime(start), "Z"), strings.TrimSuffix(formatTime(end), "Z"), includeOpen)
	rows, err := s.DB.QueryContext(ctx, fmt.Sprintf(`
		SELECT `+incidentColumns+`
		FROM incidents i JOIN checks c ON c.id = i.check_id
		WHERE i.check_id IN (%s)
		  AND ((i.status = 'resolved' AND i.resolved_at >= ? AND i.resolved_at < ?) OR (? AND i.status = 'open'))
		ORDER BY COALESCE(i.resolved_at, i.opened_at) DESC, i.id DESC
	`, strings.Join(placeholders, ",")), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanIncidents(rows)
}
