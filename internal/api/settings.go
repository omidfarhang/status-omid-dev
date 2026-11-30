package api

import (
	"database/sql"
	"net/http"
	"strconv"

	"github.com/omidfarhang/status-omid-dev/internal/models"
)

// HandleGetSettings returns key/value settings (auth required).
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
		out[k] = v
	}
	if publicURL, ok := out["public_url"]; !ok || publicURL == "" {
		out["public_url"] = s.Cfg.PublicURL
	}
	if _, ok := out["retention_days"]; !ok {
		out["retention_days"] = strconv.Itoa(s.Cfg.RetentionDays)
	}

	// Also include theme from current user for convenience.
	if u, ok := UserFromContext(r.Context()); ok {
		out["theme"] = u.Theme
	}

	writeJSON(w, http.StatusOK, out)
}

type patchSettingsRequest struct {
	PublicURL     *string `json:"public_url"`
	RetentionDays *int    `json:"retention_days"`
	Theme         *string `json:"theme"`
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

	if req.PublicURL != nil {
		if err := upsert("public_url", *req.PublicURL); err != nil {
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
	if req.Theme != nil {
		u, ok := UserFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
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

	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to commit settings")
		return
	}

	s.HandleGetSettings(w, r)
}

// HandlePublicStatus returns a stub public status payload (no auth).
func (s *Server) HandlePublicStatus(w http.ResponseWriter, r *http.Request) {
	var title, blurb string
	err := s.DB.QueryRowContext(r.Context(),
		`SELECT title, blurb FROM status_page WHERE id = 1`,
	).Scan(&title, &blurb)
	if err != nil && err != sql.ErrNoRows {
		writeError(w, http.StatusInternalServerError, "failed to load status page")
		return
	}
	if title == "" {
		title = "Status"
	}

	needs, _ := s.Auth.NeedsSetup(r.Context())
	payload := models.PublicStatus{
		Title:       title,
		Blurb:       blurb,
		Overall:     "unknown",
		SetupNeeded: needs,
		Message:     "Monitoring is being configured.",
	}
	writeJSON(w, http.StatusOK, payload)
}

// HandleOverview returns a stub overview (auth required).
func (s *Server) HandleOverview(w http.ResponseWriter, r *http.Request) {
	var agentsOnline, agentsOffline int
	_ = s.DB.QueryRowContext(r.Context(), `SELECT COUNT(*) FROM agents WHERE online = 1`).Scan(&agentsOnline)
	_ = s.DB.QueryRowContext(r.Context(), `SELECT COUNT(*) FROM agents WHERE online = 0`).Scan(&agentsOffline)

	writeJSON(w, http.StatusOK, models.OverviewStub{
		ChecksUp:      0,
		ChecksDown:    0,
		ChecksUnknown: 0,
		AgentsOnline:  agentsOnline,
		AgentsOffline: agentsOffline,
	})
}
