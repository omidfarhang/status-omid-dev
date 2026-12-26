package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
	"github.com/omidfarhang/status-omid-dev/internal/version"
)

// decorateAgentVersion marks whether a remote agent is behind main's build version.
func decorateAgentVersion(a *models.Agent) {
	if a == nil {
		return
	}
	a.ExpectedVersion = version.Version
	a.Outdated = false
	if a.Slug != nil && *a.Slug == "local" {
		return
	}
	ver := ""
	if a.Version != nil {
		ver = *a.Version
	}
	a.Outdated = version.IsOutdated(ver, version.Version)
}

func decorateAgentVersions(list []models.Agent) {
	for i := range list {
		decorateAgentVersion(&list[i])
	}
}

// HandleListAgents lists local and remote agents.
// Optional limit/offset paginate; omit limit for the full accessible set.
func (s *Server) HandleListAgents(w http.ResponseWriter, r *http.Request) {
	limit, offset := parsePageParams(r)
	f := store.ListAgentsFilter{Limit: limit, Offset: offset}
	if status := r.URL.Query().Get("status"); status != "" {
		if status != "online" && status != "offline" {
			writeError(w, http.StatusBadRequest, "invalid agent status")
			return
		}
		online := status == "online"
		f.Online = &online
	}
	if u, ok := UserFromContext(r.Context()); ok && !u.IsAdmin() {
		f.ApplyTeamACL = true
		f.TeamIDs = u.TeamIDs
	}
	list, total, err := s.Store.ListAgents(r.Context(), f)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list agents")
		return
	}
	decorateAgentVersions(list)
	if r.URL.Query().Get("health") == "1" {
		if err := s.Store.LoadAgentHealth(r.Context(), list, time.Now()); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load agent health")
			return
		}
	}
	writePage(w, list, total, limit, offset)
}

// HandleGetAgent returns one agent.
func (s *Server) HandleGetAgent(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	a, err := s.Store.GetAgent(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "agent not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load agent")
		return
	}
	if !s.requireResourceAccess(w, r, a.TeamID) {
		return
	}
	decorateAgentVersion(a)
	if r.URL.Query().Get("health") == "1" {
		now := time.Now()
		list := []models.Agent{*a}
		if err := s.Store.LoadAgentHealth(r.Context(), list, now); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load agent health")
			return
		}
		a = &list[0]
		if a.Health != nil {
			since := now.Add(-time.Hour)
			oldest := now.Add(-models.AgentHealthHistoryRetention)
			if r.URL.Query().Get("health_window") == "24h" {
				since = oldest
			}
			if cursor := r.URL.Query().Get("health_since"); cursor != "" {
				millis, parseErr := strconv.ParseInt(cursor, 10, 64)
				if parseErr != nil {
					writeError(w, http.StatusBadRequest, "invalid health history cursor")
					return
				}
				since = time.UnixMilli(millis)
				if since.Before(oldest) {
					since = oldest
				}
			}
			a.HealthHistory, err = s.Store.AgentHealthHistory(r.Context(), id, since)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "failed to load agent health history")
				return
			}
		}
	}
	writeJSON(w, http.StatusOK, a)
}

type agentWriteRequest struct {
	Name             string  `json:"name"`
	LabelsJSON       string  `json:"labels_json"`
	ProbeAddress     *string `json:"probe_address"`
	ControlDirection string  `json:"control_direction"`
	ControlAddress   *string `json:"control_address"`
	TeamID           *int64  `json:"team_id"`
	ClearTeam        bool    `json:"clear_team"`
}

func (req *agentWriteRequest) normalize() {
	req.Name = strings.TrimSpace(req.Name)
	req.LabelsJSON = strings.TrimSpace(req.LabelsJSON)
	req.ControlDirection = store.NormalizeControlDirection(req.ControlDirection)
	if req.ProbeAddress != nil {
		p := strings.TrimSpace(*req.ProbeAddress)
		req.ProbeAddress = &p
	}
	if req.ControlAddress != nil {
		p := strings.TrimSpace(*req.ControlAddress)
		req.ControlAddress = &p
	}
}

// HandleCreateAgent enrolls a remote agent and returns a one-time plaintext token.
func (s *Server) HandleCreateAgent(w http.ResponseWriter, r *http.Request) {
	var req agentWriteRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	req.normalize()

	a, err := s.Store.CreateAgent(r.Context(), store.CreateAgentInput{
		Name:             req.Name,
		LabelsJSON:       req.LabelsJSON,
		ProbeAddress:     req.ProbeAddress,
		ControlDirection: req.ControlDirection,
		ControlAddress:   req.ControlAddress,
		TeamID:           req.TeamID,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if s.Scheduler != nil {
		s.Scheduler.NotifyChange()
	}
	decorateAgentVersion(a)
	writeJSON(w, http.StatusCreated, a)
}

// HandleUpdateAgent patches agent metadata.
func (s *Server) HandleUpdateAgent(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var req agentWriteRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	req.normalize()

	a, err := s.Store.UpdateAgent(r.Context(), id, store.UpdateAgentInput{
		Name:             req.Name,
		LabelsJSON:       req.LabelsJSON,
		ProbeAddress:     req.ProbeAddress,
		ControlDirection: req.ControlDirection,
		ControlAddress:   req.ControlAddress,
		TeamID:           req.TeamID,
		ClearTeam:        req.ClearTeam,
	})
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "agent not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if s.Scheduler != nil {
		s.Scheduler.NotifyChange()
	}
	decorateAgentVersion(a)
	writeJSON(w, http.StatusOK, a)
}

// HandleRotateAgentToken issues a new enrollment token (plaintext returned once).
func (s *Server) HandleRotateAgentToken(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	a, err := s.Store.RotateAgentToken(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "agent not found")
		return
	}
	if errors.Is(err, store.ErrLocalAgent) {
		writeError(w, http.StatusBadRequest, "cannot rotate token for built-in local agent")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to rotate token")
		return
	}
	if s.Scheduler != nil {
		s.Scheduler.NotifyChange()
	}
	decorateAgentVersion(a)
	writeJSON(w, http.StatusOK, a)
}

// HandleGetAgentStatusPage returns optional agent-local status page settings.
func (s *Server) HandleGetAgentStatusPage(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	a, err := s.Store.GetAgent(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "agent not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load agent")
		return
	}
	if !s.requireResourceAccess(w, r, a.TeamID) {
		return
	}
	cfg, err := s.Store.GetAgentStatusPageConfig(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "agent not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load status page config")
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

type agentStatusPageRequest struct {
	Enabled            bool     `json:"enabled"`
	ListenAddr         string   `json:"listen_addr"`
	Title              string   `json:"title"`
	Blurb              string   `json:"blurb"`
	BrandName          string   `json:"brand_name"`
	LogoURL            string   `json:"logo_url"`
	FaviconURL         string   `json:"favicon_url"`
	CheckIDs           []int64  `json:"check_ids"`
	RefreshIntervalSec int      `json:"refresh_interval_sec"`
	DefaultInterval    string   `json:"default_interval"`
	AllowedIntervals   []string `json:"allowed_intervals"`
	DefaultWindow      string   `json:"default_window"`
	AllowedWindows     []string `json:"allowed_windows"`
}

// HandlePutAgentStatusPage updates agent-local status page settings and bumps config_version.
func (s *Server) HandlePutAgentStatusPage(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var req agentStatusPageRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	if req.CheckIDs == nil {
		req.CheckIDs = []int64{}
	}
	cfg, err := s.Store.UpdateAgentStatusPageConfig(r.Context(), id, models.AgentStatusPageConfig{
		Enabled:            req.Enabled,
		ListenAddr:         req.ListenAddr,
		Title:              req.Title,
		Blurb:              req.Blurb,
		BrandName:          req.BrandName,
		LogoURL:            req.LogoURL,
		FaviconURL:         req.FaviconURL,
		CheckIDs:           req.CheckIDs,
		RefreshIntervalSec: req.RefreshIntervalSec,
		DefaultInterval:    req.DefaultInterval,
		AllowedIntervals:   req.AllowedIntervals,
		DefaultWindow:      req.DefaultWindow,
		AllowedWindows:     req.AllowedWindows,
	})
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "agent not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if s.Scheduler != nil {
		s.Scheduler.NotifyChange()
	}
	writeJSON(w, http.StatusOK, cfg)
}

// HandleDeleteAgent removes a remote agent (local agent is protected).
func (s *Server) HandleDeleteAgent(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	err = s.Store.DeleteAgent(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "agent not found")
		return
	}
	if errors.Is(err, store.ErrLocalAgent) {
		writeError(w, http.StatusBadRequest, "cannot delete built-in local agent")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete agent")
		return
	}
	if s.Scheduler != nil {
		s.Scheduler.NotifyChange()
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
