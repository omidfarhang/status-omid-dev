package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

// HandleListIncidents returns the incident timeline scoped to accessible checks.
func (s *Server) HandleListIncidents(w http.ResponseWriter, r *http.Request) {
	f := store.ListIncidentsFilter{Limit: 50}
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			f.Limit = n
		}
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			f.Offset = n
		}
	}
	if v := r.URL.Query().Get("status"); v != "" {
		f.Status = v
	}
	if v := r.URL.Query().Get("check_id"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid check_id")
			return
		}
		c, err := s.Store.GetCheck(r.Context(), id)
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not found")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load check")
			return
		}
		if !s.requireResourceAccess(w, r, c.TeamID) {
			return
		}
		f.CheckID = &id
	}
	if v := r.URL.Query().Get("agent_id"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid agent_id")
			return
		}
		a, err := s.Store.GetAgent(r.Context(), id)
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not found")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load agent")
			return
		}
		if !s.requireResourceAccess(w, r, a.TeamID) {
			return
		}
		f.AgentID = &id
	}
	if u, ok := UserFromContext(r.Context()); ok && !u.IsAdmin() {
		f.ApplyTeamACL = true
		f.TeamIDs = u.TeamIDs
	}
	list, err := s.Store.ListIncidents(r.Context(), f)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list incidents")
		return
	}
	if list == nil {
		list = []models.Incident{}
	}
	writeJSON(w, http.StatusOK, list)
}

// HandleGetIncident returns incident detail with timeline.
func (s *Server) HandleGetIncident(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	detail, err := s.Store.GetIncidentDetail(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "incident not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load incident")
		return
	}
	c, err := s.Store.GetCheck(r.Context(), detail.CheckID)
	if errors.Is(err, store.ErrNotFound) {
		// Orphaned incident: hide from non-admins.
		if u, ok := UserFromContext(r.Context()); ok && !u.IsAdmin() {
			writeError(w, http.StatusNotFound, "incident not found")
			return
		}
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load incident")
		return
	} else if !s.requireResourceAccess(w, r, c.TeamID) {
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

type postIncidentUpdateRequest struct {
	Status  string `json:"status"`
	Message string `json:"message"`
}

// HandlePostIncidentUpdate appends an admin timeline update (investigating / monitoring / resolved).
func (s *Server) HandlePostIncidentUpdate(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var req postIncidentUpdateRequest
	if err := decodeJSONAllowEmpty(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	status := strings.ToLower(strings.TrimSpace(req.Status))
	if status == "" {
		status = models.IncidentUpdateMonitoring
	}
	u, err := s.Store.CreateIncidentUpdate(r.Context(), id, status, req.Message)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "incident not found")
			return
		}
		if strings.Contains(err.Error(), "invalid update status") {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to create update")
		return
	}
	writeJSON(w, http.StatusCreated, u)
}
