package api

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/auth"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

// settingKeysSecret are omitted from GET /api/settings for all roles.
// Admins load SSO via GET /api/settings/sso (secrets redacted there).
var settingKeysSecret = map[string]struct{}{
	auth.SSOConfigKey: {},
}

// HandleGetSettings returns key/value settings (auth required).
// Secret keys such as sso_config are never included; use the admin SSO endpoints instead.
func (s *Server) HandleGetSettings(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.QueryContext(r.Context(), `SELECT key, value FROM settings ORDER BY key`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load settings")
		return
	}
	defer rows.Close()

	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to read settings")
			return
		}
		if _, secret := settingKeysSecret[k]; secret {
			continue
		}
		out[k] = v
	}
	if publicURL, ok := out["public_url"]; !ok || publicURL == "" {
		out["public_url"] = s.Cfg.PublicURL
	}
	if _, ok := out["retention_days"]; !ok {
		out["retention_days"] = strconv.Itoa(s.Cfg.RetentionDays)
	}
	// Documented agent-local default (STATUS_RETENTION on the agent; not editable here).
	out["agent_retention"] = "24h (STATUS_RETENTION, min 24h)"

	for _, key := range []string{"brand_name", "logo_url", "favicon_url"} {
		if _, ok := out[key]; !ok {
			out[key] = ""
		}
	}

	// Also include theme from current user for convenience.
	if u, ok := UserFromContext(r.Context()); ok {
		out["theme"] = u.Theme
		out["timezone"] = u.Timezone
	}

	writeJSON(w, http.StatusOK, out)
}

type patchSettingsRequest struct {
	PublicURL     *string `json:"public_url"`
	RetentionDays *int    `json:"retention_days"`
	Theme         *string `json:"theme"`
	Timezone      *string `json:"timezone"`
	BrandName     *string `json:"brand_name"`
	LogoURL       *string `json:"logo_url"`
	FaviconURL    *string `json:"favicon_url"`
}

// HandlePatchSettings updates a subset of settings (auth required).
func (s *Server) HandlePatchSettings(w http.ResponseWriter, r *http.Request) {
	var req patchSettingsRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}

	tx, err := s.DB.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to begin transaction")
		return
	}
	defer func() { _ = tx.Rollback() }()

	upsert := func(key, value string) error {
		_, err := tx.ExecContext(r.Context(), `
			INSERT INTO settings (key, value) VALUES (?, ?)
			ON CONFLICT(key) DO UPDATE SET value = excluded.value
		`, key, value)
		return err
	}

	u, ok := UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	brandingTouched := req.BrandName != nil || req.LogoURL != nil || req.FaviconURL != nil
	if (req.PublicURL != nil || req.RetentionDays != nil || brandingTouched) && !u.CanWrite() {
		writeError(w, http.StatusForbidden, "admin role required")
		return
	}

	if req.PublicURL != nil {
		publicURL := strings.TrimSpace(*req.PublicURL)
		if publicURL != "" {
			u, err := url.Parse(publicURL)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				writeError(w, http.StatusBadRequest, "public_url must be an absolute http(s) URL")
				return
			}
			publicURL = strings.TrimRight(publicURL, "/")
		}
		if err := upsert("public_url", publicURL); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to save public_url")
			return
		}
	}
	if req.RetentionDays != nil {
		if *req.RetentionDays < 1 {
			writeError(w, http.StatusBadRequest, "retention_days must be >= 1")
			return
		}
		if err := upsert("retention_days", strconv.Itoa(*req.RetentionDays)); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to save retention_days")
			return
		}
	}
	if req.BrandName != nil {
		if err := upsert("brand_name", strings.TrimSpace(*req.BrandName)); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to save brand_name")
			return
		}
	}
	if req.LogoURL != nil {
		if err := upsert("logo_url", strings.TrimSpace(*req.LogoURL)); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to save logo_url")
			return
		}
	}
	if req.FaviconURL != nil {
		if err := upsert("favicon_url", strings.TrimSpace(*req.FaviconURL)); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to save favicon_url")
			return
		}
	}
	if req.Theme != nil {
		theme := *req.Theme
		switch theme {
		case "light", "dark", "system":
		default:
			writeError(w, http.StatusBadRequest, "theme must be light, dark, or system")
			return
		}
		if _, err := tx.ExecContext(r.Context(), `UPDATE users SET theme = ? WHERE id = ?`, theme, u.ID); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to save theme")
			return
		}
	}

	if req.Timezone != nil {
		zone := strings.TrimSpace(*req.Timezone)
		if _, err := store.DisplayLocation(zone); err != nil {
			writeError(w, http.StatusBadRequest, "invalid timezone")
			return
		}
		if _, err := tx.ExecContext(r.Context(), "UPDATE users SET timezone = ? WHERE id = ?", zone, u.ID); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to save timezone")
			return
		}
		*req.Timezone = zone
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to commit settings")
		return
	}

	if req.Timezone != nil {
		u.Timezone = *req.Timezone
	}
	if req.Theme != nil {
		if u, ok := UserFromContext(r.Context()); ok {
			u.Theme = *req.Theme
		}
	}

	// Inherited agent branding (and absolutized /media URLs) resolve at snapshot time.
	if (brandingTouched || req.PublicURL != nil) && s.Store != nil {
		_ = s.Store.BumpAllAgentConfigVersions(r.Context())
		if s.Scheduler != nil {
			s.Scheduler.NotifyChange()
		}
	}

	s.HandleGetSettings(w, r)
}

// HandlePublicBranding returns instance brand name / logo / favicon (no auth).
func (s *Server) HandlePublicBranding(w http.ResponseWriter, r *http.Request) {
	out := map[string]string{
		"brand_name":  "",
		"logo_url":    "",
		"favicon_url": "",
	}
	if s.DB != nil {
		rows, err := s.DB.QueryContext(r.Context(), `
			SELECT key, value FROM settings
			WHERE key IN ('brand_name', 'logo_url', 'favicon_url')
		`)
		if err == nil {
			defer rows.Close()
			for rows.Next() {
				var k, v string
				if err := rows.Scan(&k, &v); err != nil {
					continue
				}
				out[k] = v
			}
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// HandleOverview returns dashboard counts, recent problems, and history charts (auth required).
func userLocation(r *http.Request) *time.Location {
	zone := r.URL.Query().Get("timezone")
	if user, ok := UserFromContext(r.Context()); ok && user.Timezone != "" {
		zone = user.Timezone
	}
	location, err := store.DisplayLocation(zone)
	if err != nil {
		return time.UTC
	}
	return location
}

func (s *Server) HandleOverview(w http.ResponseWriter, r *http.Request) {
	location := userLocation(r)
	if s.Store == nil {
		writeError(w, http.StatusInternalServerError, "store not configured")
		return
	}
	window := r.URL.Query().Get("window")
	if window == "" {
		window = "30d"
	}
	u, _ := UserFromContext(r.Context())
	if u != nil && !u.IsAdmin() {
		ov, err := s.scopedOverview(r.Context(), u, window, location)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load overview")
			return
		}
		writeJSON(w, http.StatusOK, ov)
		return
	}
	ov, err := s.Store.OverviewWithHistory(r.Context(), window, location)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load overview")
		return
	}
	writeJSON(w, http.StatusOK, ov)
}

// scopedOverview builds overview aggregates limited to checks/agents the user can access.
func (s *Server) scopedOverview(ctx context.Context, u *models.User, window string, location *time.Location) (*models.Overview, error) {
	checks, _, err := s.Store.ListChecks(ctx, store.ListChecksFilter{
		ApplyTeamACL: true,
		TeamIDs:      u.TeamIDs,
	})
	if err != nil {
		return nil, err
	}

	agents, _, err := s.Store.ListAgents(ctx, store.ListAgentsFilter{
		ApplyTeamACL: true,
		TeamIDs:      u.TeamIDs,
	})
	if err != nil {
		return nil, err
	}

	ov := &models.Overview{
		TopProblems:     topProblemsFromChecks(checks, 5),
		RecentIncidents: []models.Incident{},
	}
	rebuildOverviewCounts(ov, checks, agents)

	incs, _, err := s.Store.ListIncidents(ctx, store.ListIncidentsFilter{
		Limit:        5,
		OpenFirst:    true,
		ApplyTeamACL: true,
		TeamIDs:      u.TeamIDs,
	})
	if err != nil {
		return nil, err
	}
	ov.RecentIncidents = incs

	checkIDs := make([]int64, len(checks))
	for i, c := range checks {
		checkIDs[i] = c.ID
	}
	now := time.Now().In(location)
	hist, win, err := s.Store.OverviewHistoryForChecks(ctx, window, now, checkIDs)
	if err != nil {
		return nil, err
	}
	ov.History = hist
	ov.HistoryWindow = win
	if err := s.Store.LoadOverviewDiagnostics(ctx, ov, store.ListAgentsFilter{ApplyTeamACL: true, TeamIDs: u.TeamIDs}); err != nil {
		return nil, err
	}
	return ov, nil
}
