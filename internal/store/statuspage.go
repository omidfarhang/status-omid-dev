package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
)

var (
	// ErrStatusPageSlugTaken is returned when a slug collides with another page.
	ErrStatusPageSlugTaken = errors.New("status page slug already in use")
	// ErrStatusPageHostTaken is returned when a custom host collides with another page.
	ErrStatusPageHostTaken = errors.New("status page custom host already in use")
	// ErrStatusPageLastDefault is returned when deleting or unsetting the only default page.
	ErrStatusPageLastDefault = errors.New("cannot remove the only default status page")
)

// PublicStatusOpts controls history resolution and which page to load.
type PublicStatusOpts struct {
	SkipEvents bool
	Interval   string
	Window     string
	Group      string
	End        time.Time // zero = now
	Slug       string    // when set, load that page (takes precedence over Host)
	Host       string    // optional Host / X-Forwarded-Host; used when Slug empty
}

// StatusPageWriteInput is create/update payload for a status page.
type StatusPageWriteInput struct {
	Slug       string
	Title      string
	Blurb      string
	IsDefault  bool
	CustomHost string
	LogoURL    string
	FaviconURL string
	CheckIDs   []int64
	Settings   models.StatusPageSettings
}

// GetStatusPageConfig returns the default public status page (legacy helper).
func (s *Store) GetStatusPageConfig(ctx context.Context) (*models.StatusPageConfig, error) {
	return s.GetDefaultStatusPage(ctx)
}

// GetDefaultStatusPage returns the page marked is_default, or the lowest-id page as fallback.
func (s *Store) GetDefaultStatusPage(ctx context.Context) (*models.StatusPageConfig, error) {
	cfg, err := s.getStatusPageRow(ctx, `SELECT id, slug, title, blurb, is_default, custom_host, logo_url, favicon_url, settings_json
		FROM status_page WHERE is_default = 1 ORDER BY id ASC LIMIT 1`)
	if err == nil {
		return cfg, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	cfg, err = s.getStatusPageRow(ctx, `SELECT id, slug, title, blurb, is_default, custom_host, logo_url, favicon_url, settings_json
		FROM status_page ORDER BY id ASC LIMIT 1`)
	if errors.Is(err, ErrNotFound) {
		return &models.StatusPageConfig{
			Slug:      "default",
			Title:     "Status",
			Blurb:     "",
			IsDefault: true,
			CheckIDs:  []int64{},
			Settings:  models.DefaultStatusPageSettings(),
		}, nil
	}
	return cfg, err
}

// ListStatusPages returns all status pages ordered by default first, then title.
// ListStatusPagesFilter pages the status pages list.
type ListStatusPagesFilter struct {
	Limit  int
	Offset int
}

func (s *Store) ListStatusPages(ctx context.Context, f ListStatusPagesFilter) ([]models.StatusPageConfig, int, error) {
	f.Limit, f.Offset = NormalizePage(f.Limit, f.Offset)
	var total int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM status_page`).Scan(&total); err != nil {
		return nil, 0, err
	}

	q := `
		SELECT id, slug, title, blurb, is_default, custom_host, logo_url, favicon_url, settings_json
		FROM status_page
		ORDER BY is_default DESC, title ASC, id ASC`
	args := []any{}
	q, args = appendLimitOffset(q, args, f.Limit, f.Offset)
	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	type rawPage struct {
		id, isDefaultInt                int64
		slug, title, blurb, settingsRaw string
		logoURL, faviconURL             string
		customHost                      sql.NullString
	}
	var raw []rawPage
	for rows.Next() {
		var p rawPage
		if err := rows.Scan(
			&p.id, &p.slug, &p.title, &p.blurb, &p.isDefaultInt,
			&p.customHost, &p.logoURL, &p.faviconURL, &p.settingsRaw,
		); err != nil {
			return nil, 0, err
		}
		raw = append(raw, p)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	out := make([]models.StatusPageConfig, 0, len(raw))
	for _, p := range raw {
		ids, err := s.statusPageCheckIDs(ctx, p.id)
		if err != nil {
			return nil, 0, err
		}
		if ids == nil {
			ids = []int64{}
		}
		settings, err := parseStatusPageSettingsJSON(p.settingsRaw, ids)
		if err != nil {
			settings = models.DefaultStatusPageSettings()
		}
		host := ""
		if p.customHost.Valid {
			host = p.customHost.String
		}
		out = append(out, models.StatusPageConfig{
			ID:         p.id,
			Slug:       p.slug,
			Title:      p.title,
			Blurb:      p.blurb,
			IsDefault:  p.isDefaultInt != 0,
			CustomHost: host,
			LogoURL:    p.logoURL,
			FaviconURL: p.faviconURL,
			CheckIDs:   ids,
			Settings:   settings,
		})
	}
	return out, total, nil
}

// GetStatusPage returns one page by id.
func (s *Store) GetStatusPage(ctx context.Context, id int64) (*models.StatusPageConfig, error) {
	return s.getStatusPageRow(ctx, `SELECT id, slug, title, blurb, is_default, custom_host, logo_url, favicon_url, settings_json
		FROM status_page WHERE id = ?`, id)
}

// GetStatusPageBySlug returns one page by slug.
func (s *Store) GetStatusPageBySlug(ctx context.Context, slug string) (*models.StatusPageConfig, error) {
	slug = NormalizeStatusPageSlug(slug)
	if slug == "" {
		return nil, ErrNotFound
	}
	return s.getStatusPageRow(ctx, `SELECT id, slug, title, blurb, is_default, custom_host, logo_url, favicon_url, settings_json
		FROM status_page WHERE slug = ?`, slug)
}

// GetStatusPageByHost returns the page mapped to a custom host (hostname, no port).
func (s *Store) GetStatusPageByHost(ctx context.Context, host string) (*models.StatusPageConfig, error) {
	host = NormalizeStatusPageHost(host)
	if host == "" {
		return nil, ErrNotFound
	}
	return s.getStatusPageRow(ctx, `SELECT id, slug, title, blurb, is_default, custom_host, logo_url, favicon_url, settings_json
		FROM status_page WHERE lower(custom_host) = ?`, host)
}

func (s *Store) getStatusPageRow(ctx context.Context, query string, args ...any) (*models.StatusPageConfig, error) {
	row := s.DB.QueryRowContext(ctx, query, args...)
	cfg, err := s.scanStatusPage(ctx, row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return cfg, err
}

type statusPageScanner interface {
	Scan(dest ...any) error
}

func (s *Store) scanStatusPage(ctx context.Context, row statusPageScanner) (*models.StatusPageConfig, error) {
	var (
		id                              int64
		slug, title, blurb, settingsRaw string
		logoURL, faviconURL             string
		customHost                      sql.NullString
		isDefaultInt                    int
	)
	err := row.Scan(&id, &slug, &title, &blurb, &isDefaultInt, &customHost, &logoURL, &faviconURL, &settingsRaw)
	if err != nil {
		return nil, err
	}
	ids, err := s.statusPageCheckIDs(ctx, id)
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
	host := ""
	if customHost.Valid {
		host = customHost.String
	}
	return &models.StatusPageConfig{
		ID:         id,
		Slug:       slug,
		Title:      title,
		Blurb:      blurb,
		IsDefault:  isDefaultInt != 0,
		CustomHost: host,
		LogoURL:    logoURL,
		FaviconURL: faviconURL,
		CheckIDs:   ids,
		Settings:   settings,
	}, nil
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

func (s *Store) statusPageCheckIDs(ctx context.Context, pageID int64) ([]int64, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT check_id FROM status_page_checks
		WHERE status_page_id = ?
		ORDER BY sort_order ASC, check_id ASC
	`, pageID)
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

// NormalizeStatusPageSlug lowercases and slugifies a page slug.
func NormalizeStatusPageSlug(s string) string {
	s = slugifyGroup(s)
	if len(s) > 64 {
		s = strings.Trim(s[:64], "-")
	}
	return s
}

// NormalizeStatusPageHost returns a lowercase hostname without port.
func NormalizeStatusPageHost(host string) string {
	host = strings.TrimSpace(strings.ToLower(host))
	if host == "" {
		return ""
	}
	// X-Forwarded-Host may be a comma-separated list.
	if i := strings.IndexByte(host, ','); i >= 0 {
		host = strings.TrimSpace(host[:i])
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.TrimSuffix(host, ".")
	return host
}

func normalizeStatusPageWrite(in StatusPageWriteInput) (StatusPageWriteInput, error) {
	out := in
	out.Title = strings.TrimSpace(in.Title)
	if out.Title == "" {
		out.Title = "Status"
	}
	out.Blurb = in.Blurb
	out.Slug = NormalizeStatusPageSlug(in.Slug)
	if out.Slug == "" {
		out.Slug = NormalizeStatusPageSlug(out.Title)
	}
	if out.Slug == "" {
		out.Slug = "status"
	}
	out.CustomHost = NormalizeStatusPageHost(in.CustomHost)
	out.LogoURL = strings.TrimSpace(in.LogoURL)
	out.FaviconURL = strings.TrimSpace(in.FaviconURL)

	seen := map[int64]struct{}{}
	out.CheckIDs = make([]int64, 0, len(in.CheckIDs))
	for _, checkID := range in.CheckIDs {
		if checkID <= 0 {
			continue
		}
		if _, ok := seen[checkID]; ok {
			continue
		}
		seen[checkID] = struct{}{}
		out.CheckIDs = append(out.CheckIDs, checkID)
	}
	settings, err := NormalizeStatusPageSettings(in.Settings, out.CheckIDs)
	if err != nil {
		return out, err
	}
	out.Settings = settings
	return out, nil
}

func (s *Store) replaceStatusPageChecks(ctx context.Context, tx dbTx, pageID int64, checkIDs []int64) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM status_page_checks WHERE status_page_id = ?`, pageID); err != nil {
		return err
	}
	order := 0
	for _, checkID := range checkIDs {
		var exists int
		err := tx.QueryRowContext(ctx, `SELECT 1 FROM checks WHERE id = ?`, checkID).Scan(&exists)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO status_page_checks (status_page_id, check_id, sort_order)
			VALUES (?, ?, ?)
		`, pageID, checkID, order)
		if err != nil {
			return err
		}
		order++
	}
	return nil
}

// dbTx is the subset of *db.Tx we need (avoid import cycle noise).
type dbTx interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	ExecInsertID(ctx context.Context, query string, args ...any) (int64, error)
}

func (s *Store) clearOtherDefaults(ctx context.Context, tx dbTx, keepID int64) error {
	_, err := tx.ExecContext(ctx, `UPDATE status_page SET is_default = 0 WHERE id <> ? AND is_default = 1`, keepID)
	return err
}

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unique") || strings.Contains(msg, "duplicate")
}

// CreateStatusPage inserts a new public status page.
func (s *Store) CreateStatusPage(ctx context.Context, in StatusPageWriteInput) (*models.StatusPageConfig, error) {
	norm, err := normalizeStatusPageWrite(in)
	if err != nil {
		return nil, err
	}
	settingsJSON, err := json.Marshal(norm.Settings)
	if err != nil {
		return nil, err
	}

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var count int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM status_page`).Scan(&count); err != nil {
		return nil, err
	}
	isDefault := norm.IsDefault || count == 0
	defVal := 0
	if isDefault {
		defVal = 1
	}

	var host any
	if norm.CustomHost != "" {
		host = norm.CustomHost
	}

	id, err := tx.ExecInsertID(ctx, `
		INSERT INTO status_page (slug, title, blurb, is_default, custom_host, logo_url, favicon_url, settings_json)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, norm.Slug, norm.Title, norm.Blurb, defVal, host, norm.LogoURL, norm.FaviconURL, string(settingsJSON))
	if err != nil {
		if isUniqueViolation(err) {
			if strings.Contains(strings.ToLower(err.Error()), "host") {
				return nil, ErrStatusPageHostTaken
			}
			return nil, ErrStatusPageSlugTaken
		}
		return nil, err
	}
	if isDefault {
		if err := s.clearOtherDefaults(ctx, tx, id); err != nil {
			return nil, err
		}
	}
	if err := s.replaceStatusPageChecks(ctx, tx, id, norm.CheckIDs); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetStatusPage(ctx, id)
}

// UpdateStatusPage replaces fields and check associations for a page.
func (s *Store) UpdateStatusPage(ctx context.Context, id int64, in StatusPageWriteInput) (*models.StatusPageConfig, error) {
	existing, err := s.GetStatusPage(ctx, id)
	if err != nil {
		return nil, err
	}
	norm, err := normalizeStatusPageWrite(in)
	if err != nil {
		return nil, err
	}
	settingsJSON, err := json.Marshal(norm.Settings)
	if err != nil {
		return nil, err
	}

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	isDefault := norm.IsDefault
	if existing.IsDefault && !norm.IsDefault {
		var others int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM status_page WHERE is_default = 1 AND id <> ?`, id).Scan(&others); err != nil {
			return nil, err
		}
		if others == 0 {
			return nil, ErrStatusPageLastDefault
		}
	}
	defVal := 0
	if isDefault {
		defVal = 1
	}
	var host any
	if norm.CustomHost != "" {
		host = norm.CustomHost
	}

	_, err = tx.ExecContext(ctx, `
		UPDATE status_page SET
			slug = ?, title = ?, blurb = ?, is_default = ?, custom_host = ?,
			logo_url = ?, favicon_url = ?, settings_json = ?
		WHERE id = ?
	`, norm.Slug, norm.Title, norm.Blurb, defVal, host, norm.LogoURL, norm.FaviconURL, string(settingsJSON), id)
	if err != nil {
		if isUniqueViolation(err) {
			if strings.Contains(strings.ToLower(err.Error()), "host") {
				return nil, ErrStatusPageHostTaken
			}
			return nil, ErrStatusPageSlugTaken
		}
		return nil, err
	}
	if isDefault {
		if err := s.clearOtherDefaults(ctx, tx, id); err != nil {
			return nil, err
		}
	}
	if err := s.replaceStatusPageChecks(ctx, tx, id, norm.CheckIDs); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetStatusPage(ctx, id)
}

// DeleteStatusPage removes a page. Refuses when it is the only page or the sole default.
func (s *Store) DeleteStatusPage(ctx context.Context, id int64) error {
	existing, err := s.GetStatusPage(ctx, id)
	if err != nil {
		return err
	}
	var count int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM status_page`).Scan(&count); err != nil {
		return err
	}
	if count <= 1 {
		return ErrStatusPageLastDefault
	}
	if existing.IsDefault {
		return ErrStatusPageLastDefault
	}
	res, err := s.DB.ExecContext(ctx, `DELETE FROM status_page WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// UpdateStatusPageConfig updates the default page's content (legacy helper).
func (s *Store) UpdateStatusPageConfig(ctx context.Context, cfg models.StatusPageConfig) (*models.StatusPageConfig, error) {
	def, err := s.GetDefaultStatusPage(ctx)
	if err != nil {
		return nil, err
	}
	in := StatusPageWriteInput{
		Slug:       def.Slug,
		Title:      cfg.Title,
		Blurb:      cfg.Blurb,
		IsDefault:  true,
		CustomHost: def.CustomHost,
		LogoURL:    def.LogoURL,
		FaviconURL: def.FaviconURL,
		CheckIDs:   cfg.CheckIDs,
		Settings:   cfg.Settings,
	}
	if def.ID == 0 {
		return s.CreateStatusPage(ctx, in)
	}
	return s.UpdateStatusPage(ctx, def.ID, in)
}

// ResolvePublicStatusPage picks a page from slug, host, or default.
func (s *Store) ResolvePublicStatusPage(ctx context.Context, slug, host string) (*models.StatusPageConfig, error) {
	slug = NormalizeStatusPageSlug(slug)
	if slug != "" {
		return s.GetStatusPageBySlug(ctx, slug)
	}
	host = NormalizeStatusPageHost(host)
	if host != "" {
		cfg, err := s.GetStatusPageByHost(ctx, host)
		if err == nil {
			return cfg, nil
		}
		if !errors.Is(err, ErrNotFound) {
			return nil, err
		}
	}
	return s.GetDefaultStatusPage(ctx)
}

// PublicStatus builds the unauthenticated GitHub Status–like payload for the default page.
func (s *Store) PublicStatus(ctx context.Context, now time.Time) (*models.PublicStatus, error) {
	return s.PublicStatusWithOpts(ctx, now, PublicStatusOpts{})
}

// PublicStatusWithOpts builds the public payload for a specific page and history view.
func (s *Store) PublicStatusWithOpts(ctx context.Context, now time.Time, opts PublicStatusOpts) (*models.PublicStatus, error) {
	now = now.UTC()
	cfg, err := s.ResolvePublicStatusPage(ctx, opts.Slug, opts.Host)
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
		ID:          cfg.ID,
		Slug:        cfg.Slug,
		Title:       cfg.Title,
		Blurb:       cfg.Blurb,
		LogoURL:     cfg.LogoURL,
		FaviconURL:  cfg.FaviconURL,
		Components:  []models.PublicComponent{},
		Incidents:   []models.PublicIncident{},
		Settings:    publicViewSettingsWithRetention(cfg.Settings, retentionDays),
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
	for _, g := range cfg.Settings.Groups {
		for _, cid := range g.CheckIDs {
			groupByCheck[cid] = g
		}
	}

	strips, err := s.buildHistoryStrips(ctx, cfg.CheckIDs, interval, rangeStart, rangeEnd, 0)
	if err != nil {
		return nil, err
	}

	// Load maintenance windows once for the whole page (avoids N× window list queries).
	maintWindows, err := s.listEnabledMaintenanceWindows(ctx)
	if err != nil {
		return nil, err
	}

	agentViewsByCheck, err := s.publicAgentViewsForChecks(ctx, checks, interval, now, rangeStart, rangeEnd)
	if err != nil {
		return nil, err
	}

	for _, c := range checks {
		state := c.State
		if state != models.StateMaintenance {
			if checkCoveredByMaintenanceWindows(maintWindows, c.ID, now) {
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
		if agents := agentViewsByCheck[c.ID]; len(agents) >= 1 {
			if state == models.StateMaintenance {
				for idx := range agents {
					agents[idx].State = models.StateMaintenance
					agents[idx].Status = models.PublicMaintenance
				}
			}
			comp.Agents = agents
		}
		out.Components = append(out.Components, comp)
	}

	locationComponents := out.Components
	for _, group := range cfg.Settings.Groups {
		if group.ID == opts.Group {
			groupChecks := make(map[int64]bool, len(group.CheckIDs))
			for _, checkID := range group.CheckIDs {
				groupChecks[checkID] = true
			}
			locationComponents = make([]models.PublicComponent, 0, len(group.CheckIDs))
			for _, component := range out.Components {
				if groupChecks[component.ID] {
					locationComponents = append(locationComponents, component)
				}
			}
			break
		}
	}
	out.Locations = buildPublicLocations(locationComponents)
	out.Overall, out.OverallLabel, out.Message = rollupOverall(out.Components)

	if opts.SkipEvents {
		return out, nil
	}

	eventChecks := checks
	for _, group := range cfg.Settings.Groups {
		if opts.Group != group.ID {
			continue
		}
		eventChecks = make([]models.Check, 0, len(group.CheckIDs))
		for _, check := range checks {
			for _, id := range group.CheckIDs {
				if check.ID == id {
					eventChecks = append(eventChecks, check)
					break
				}
			}
		}
		break
	}
	eventCheckIDs := make([]int64, 0, len(eventChecks))
	for _, check := range eventChecks {
		eventCheckIDs = append(eventCheckIDs, check.ID)
	}
	incs, err := s.publicIncidents(ctx, eventCheckIDs, rangeStart, rangeEnd)
	if err != nil {
		return nil, err
	}
	out.Incidents = incs

	out.ScheduledMaintenance, out.PastMaintenance = publicMaintenance(maintWindows, eventChecks, now, rangeStart, rangeEnd)
	if len(out.PastMaintenance) > 50 {
		out.PastMaintenance = out.PastMaintenance[:50]
	}
	return out, nil
}

// buildPublicLocations inverts check→agent views into location→checks for the public page.
func buildPublicLocations(components []models.PublicComponent) []models.PublicLocation {
	type locAcc struct {
		id     int64
		name   string
		checks []models.PublicLocationCheck
	}
	order := make([]int64, 0)
	byID := map[int64]*locAcc{}

	for _, c := range components {
		for _, a := range c.Agents {
			acc, ok := byID[a.ID]
			if !ok {
				acc = &locAcc{id: a.ID, name: a.Name}
				byID[a.ID] = acc
				order = append(order, a.ID)
			}
			acc.checks = append(acc.checks, models.PublicLocationCheck{
				ID:       c.ID,
				Name:     c.Name,
				Status:   a.Status,
				State:    a.State,
				DayStrip: a.DayStrip,
			})
		}
	}

	out := make([]models.PublicLocation, 0, len(order))
	for _, id := range order {
		acc := byID[id]
		status, state := RollupPublicLocation(acc.checks)
		out = append(out, models.PublicLocation{
			ID:     acc.id,
			Name:   acc.name,
			State:  state,
			Status: status,
			Checks: acc.checks,
		})
	}
	return out
}

func RollupPublicLocation(checks []models.PublicLocationCheck) (status, state string) {
	var down, warn, unknown, maint int
	for _, c := range checks {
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
	switch {
	case len(checks) == 0, unknown == len(checks):
		return models.PublicUnknown, models.StateUnknown
	case down == len(checks):
		return models.PublicMajorOutage, models.StateDown
	case down > 0:
		return models.PublicPartialOutage, models.StateWarn
	case warn > 0:
		return models.PublicDegraded, models.StateWarn
	case unknown > 0:
		return models.PublicLimitedData, models.StateUnknown
	case maint == len(checks):
		return models.PublicMaintenance, models.StateMaintenance
	default:
		return models.PublicOperational, models.StateUp
	}
}

func PublicCheckResultIsFresh(checkedAt, now time.Time, intervalSec int) bool {
	return !checkedAt.IsZero() && now.Sub(checkedAt) < 3*time.Duration(max(intervalSec, 1))*time.Second
}

// publicAgentViewsForChecks builds per-agent history strips for many checks with batched queries.
// History strips are fetched once per distinct agent across the check set.
func (s *Store) publicAgentViewsForChecks(
	ctx context.Context,
	checks []models.Check,
	interval string,
	now, rangeStart, rangeEnd time.Time,
) (map[int64][]models.PublicAgentView, error) {
	out := make(map[int64][]models.PublicAgentView, len(checks))
	if len(checks) == 0 {
		return out, nil
	}
	checkIDs := make([]int64, 0, len(checks))
	for _, check := range checks {
		checkIDs = append(checkIDs, check.ID)
	}

	assignments, err := s.checkAgentIDsByCheckIDs(ctx, checkIDs)
	if err != nil {
		return nil, err
	}
	runtimesByCheck, err := s.listRuntimesForChecks(ctx, checkIDs)
	if err != nil {
		return nil, err
	}

	allAgentIDs := make([]int64, 0)
	checksByAgent := map[int64][]int64{}
	for _, checkID := range checkIDs {
		for _, aid := range assignments[checkID] {
			if _, seen := checksByAgent[aid]; !seen {
				allAgentIDs = append(allAgentIDs, aid)
			}
			checksByAgent[aid] = append(checksByAgent[aid], checkID)
		}
	}
	names, err := s.agentNamesByID(ctx, allAgentIDs)
	if err != nil {
		return nil, err
	}

	stripsByAgent := make(map[int64]map[int64][]models.PublicDayCell, len(checksByAgent))
	for aid, cids := range checksByAgent {
		strips, err := s.buildHistoryStrips(ctx, cids, interval, rangeStart, rangeEnd, aid)
		if err != nil {
			return nil, err
		}
		stripsByAgent[aid] = strips
	}

	for _, check := range checks {
		checkID := check.ID
		agentIDs := assignments[checkID]
		runtimes := runtimesByCheck[checkID]
		byID := map[int64]models.CheckRuntime{}
		for _, rt := range runtimes {
			byID[rt.AgentID] = rt
		}
		views := make([]models.PublicAgentView, 0, len(agentIDs))
		for _, aid := range agentIDs {
			rt, hasRT := byID[aid]
			state := models.StateUnknown
			if hasRT && rt.LastOK != nil && rt.LastCheckedAt != nil && PublicCheckResultIsFresh(*rt.LastCheckedAt, now, check.IntervalSec) {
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
			strip := stripsByAgent[aid][checkID]
			if strip == nil {
				strip = emptyHistoryStrip(interval, rangeStart, rangeEnd)
			}
			views = append(views, models.PublicAgentView{
				ID:       aid,
				Name:     name,
				State:    state,
				Status:   mapCheckStateToPublic(state),
				DayStrip: strip,
			})
		}
		out[checkID] = views
	}
	return out, nil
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
		SELECT id, name, type, config_json, interval_sec, timeout_ms, retries, fail_threshold, incident_logging_enabled,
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
	total          int
	ok             int
	incidents      int
	minorIncidents int
	agents         map[int64]*agentHistAgg
}

type agentHistAgg struct {
	total int
	ok    int
}

// stripStatusFromAgg maps bucket aggregates to a day-strip status.
// Check-level strips (multiple agents) use the same consensus as live state:
// all up → operational, mixed → degraded, all down → incident.
func stripStatusFromAgg(a *histAgg) string {
	if a == nil {
		return models.DayNoData
	}
	var up, down int
	for _, ag := range a.agents {
		if ag == nil || ag.total == 0 {
			continue
		}
		if ag.ok == ag.total {
			up++
		} else {
			down++
		}
	}
	switch {
	case up > 0 && down > 0:
		return models.DayDegraded
	case down > 0:
		return models.DayIncident
	case up > 0:
		return models.DayOperational
	case a.incidents > a.minorIncidents:
		return models.DayIncident
	default:
		return models.DayNoData
	}
}

const historyStripCellCap = 2200

func historyBucketDuration(interval string) time.Duration {
	switch interval {
	case models.StatusInterval1m, models.StatusIntervalRealtime:
		return time.Minute
	case models.StatusInterval3m:
		return 3 * time.Minute
	case models.StatusInterval5m:
		return 5 * time.Minute
	case models.StatusInterval10m:
		return 10 * time.Minute
	case models.StatusInterval15m:
		return 15 * time.Minute
	case models.StatusInterval1h:
		return time.Hour
	case models.StatusInterval3h:
		return 3 * time.Hour
	case models.StatusInterval6h:
		return 6 * time.Hour
	default:
		return 24 * time.Hour
	}
}

func truncateBucket(t time.Time, interval string) time.Time {
	return t.UTC().Truncate(historyBucketDuration(interval))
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
		if len(out) >= historyStripCellCap {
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
	case models.StatusInterval1m, models.StatusIntervalRealtime, models.StatusInterval3m, models.StatusInterval5m, models.StatusInterval10m, models.StatusInterval15m:
		// YYYY-MM-DDTHH:MM → rebuild as RFC3339 bucket key in Go after scan.
		bucketExpr = "substr(checked_at, 1, 16)"
	case models.StatusInterval1h, models.StatusInterval3h, models.StatusInterval6h:
		// Hourly SQL groups roll up in normalizeBucketKey.
		bucketExpr = "substr(checked_at, 1, 13)"
	default:
		bucketExpr = "substr(checked_at, 1, 10)"
	}

	rows, err := s.DB.QueryContext(ctx, fmt.Sprintf(`
		SELECT check_id, agent_id, %s AS bucket,
		       COUNT(*), COALESCE(SUM(CASE WHEN ok = 1 THEN 1 ELSE 0 END), 0)
		FROM results
		WHERE check_id IN (%s) AND checked_at >= ? AND checked_at < ?%s
		GROUP BY check_id, agent_id, bucket
	`, bucketExpr, inClause, agentFilter), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var checkID, agentIDRow int64
		var bucket string
		var total, ok int
		if err := rows.Scan(&checkID, &agentIDRow, &bucket, &total, &ok); err != nil {
			return nil, err
		}
		key := normalizeBucketKey(bucket, interval)
		m := aggs[checkID]
		if m == nil {
			continue
		}
		a := m[key]
		if a == nil {
			a = &histAgg{agents: map[int64]*agentHistAgg{}}
			m[key] = a
		}
		if a.agents == nil {
			a.agents = map[int64]*agentHistAgg{}
		}
		// Roll up finer SQL buckets into one cell.
		a.total += total
		a.ok += ok
		ag := a.agents[agentIDRow]
		if ag == nil {
			ag = &agentHistAgg{}
			a.agents[agentIDRow] = ag
		}
		ag.total += total
		ag.ok += ok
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
			SELECT check_id, opened_at, resolved_at, peak_severity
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
			var openedStr, severity string
			var resolvedNS sql.NullString
			if err := incRows.Scan(&checkID, &openedStr, &resolvedNS, &severity); err != nil {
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
					a = &histAgg{agents: map[int64]*agentHistAgg{}}
					m[key] = a
				}
				a.incidents++
				if severity == models.IncidentMinor {
					a.minorIncidents++
				}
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
			strip[i].Status = stripStatusFromAgg(a)
			if a.incidents > 0 && strip[i].Status != models.DayNoData {
				strip[i].IncidentCount = a.incidents
			} else if strip[i].Status == models.DayIncident || strip[i].Status == models.DayDegraded {
				fails := a.total - a.ok
				if fails > 0 {
					strip[i].IncidentCount = fails
				}
			}
			if a.total > 0 {
				pct := float64(a.ok) / float64(a.total) * 100
				strip[i].UptimePct = &pct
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
	case models.StatusInterval1h, models.StatusInterval3h, models.StatusInterval6h:
		// substr gives "2006-01-02T15" → RFC3339 bucket key.
		if len(raw) >= 13 {
			t, err := time.Parse("2006-01-02T15", raw[:13])
			if err == nil {
				return bucketKey(t.UTC(), interval)
			}
		}
	case models.StatusInterval1m, models.StatusIntervalRealtime, models.StatusInterval3m, models.StatusInterval5m, models.StatusInterval10m, models.StatusInterval15m:
		if len(raw) >= 16 {
			t, err := time.Parse("2006-01-02T15:04", raw[:16])
			if err == nil {
				return bucketKey(t.UTC(), interval)
			}
		}
	}
	if t, err := parseTime(raw); err == nil {
		return bucketKey(t, interval)
	}
	return raw
}

func (s *Store) publicIncidents(ctx context.Context, checkIDs []int64, rangeStart, rangeEnd time.Time) ([]models.PublicIncident, error) {
	if len(checkIDs) == 0 {
		return []models.PublicIncident{}, nil
	}
	placeholders := make([]string, len(checkIDs))
	args := make([]any, 0, len(checkIDs)+2)
	for i, id := range checkIDs {
		placeholders[i] = "?"
		args = append(args, id)
	}
	args = append(args, formatTime(rangeEnd), formatTime(rangeStart))

	rows, err := s.DB.QueryContext(ctx, fmt.Sprintf(`
		WITH visible AS (
			SELECT i.*, ROW_NUMBER() OVER (
				PARTITION BY i.status ORDER BY COALESCE(i.resolved_at, i.opened_at) DESC, i.id DESC
			) AS position
			FROM incidents i
			WHERE i.check_id IN (%s)
			  AND (i.status = 'open' OR (i.opened_at < ? AND i.resolved_at >= ?))
		)
		SELECT `+incidentColumns+`
		FROM visible i JOIN checks c ON c.id = i.check_id
		WHERE i.position <= 50
		ORDER BY COALESCE(i.resolved_at, i.opened_at) DESC, i.id DESC
	`, strings.Join(placeholders, ",")), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	incs, err := scanIncidents(rows)
	if err != nil {
		return nil, err
	}
	return s.publicIncidentDetails(ctx, incs)
}

func (s *Store) publicIncidentDetails(ctx context.Context, incs []models.Incident) ([]models.PublicIncident, error) {
	out := make([]models.PublicIncident, 0, len(incs))
	for _, inc := range incs {
		incident, err := s.publicIncidentDetail(ctx, inc)
		if err != nil {
			return nil, err
		}
		out = append(out, incident)
	}
	return out, nil
}

func (s *Store) publicIncidentDetail(ctx context.Context, inc models.Incident) (models.PublicIncident, error) {
	updates, err := s.ListIncidentUpdates(ctx, inc.ID)
	if err != nil {
		return models.PublicIncident{}, err
	}
	if updates == nil {
		updates = []models.IncidentUpdate{}
	}
	return models.PublicIncident{
		ID:           inc.ID,
		CheckID:      inc.CheckID,
		CheckName:    inc.CheckName,
		Status:       inc.Status,
		Severity:     inc.Severity,
		PeakSeverity: inc.PeakSeverity,
		OpenedAt:     inc.OpenedAt,
		ResolvedAt:   inc.ResolvedAt,
		Summary:      inc.Summary,
		Description:  inc.Description,
		FailureScope: inc.FailureScope,
		Updates:      updates,
	}, nil
}
