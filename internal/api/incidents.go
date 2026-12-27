package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

// HandleListIncidents returns the incident timeline scoped to accessible checks.
// Optional limit/offset paginate; omit limit for the full accessible set.
func (s *Server) HandleListIncidents(w http.ResponseWriter, r *http.Request) {
	limit, offset := parsePageParams(r)
	query := r.URL.Query()
	f := store.ListIncidentsFilter{
		Limit: limit, Offset: offset,
		OpenFirst:    query.Get("open_first") == "true",
		LatestUpdate: query.Get("latest_update") == "true",
		Severity:     query.Get("severity"), AgentMatch: query.Get("agent_match"),
	}
	if f.Severity != "" && f.Severity != models.IncidentMinor && f.Severity != models.IncidentMajor {
		writeError(w, http.StatusBadRequest, "invalid severity")
		return
	}
	if f.AgentMatch != "" && (query.Get("agent_id") == "" || (f.AgentMatch != "assigned" && f.AgentMatch != "reported")) {
		writeError(w, http.StatusBadRequest, "invalid agent_match")
		return
	}
	from, through := query.Get("from"), query.Get("through")
	if from != "" || through != "" {
		if query.Get("opened_at") != "" || query.Get("interval") != "" || !parseIncidentDates(&f, from, through, userLocation(r)) {
			writeError(w, http.StatusBadRequest, "invalid incident date range")
			return
		}
	}
	if start := r.URL.Query().Get("opened_at"); start != "" {
		opened, err := time.Parse(time.RFC3339, start)
		interval := map[string]time.Duration{"minute": time.Minute, "hour": time.Hour, "day": 24 * time.Hour}[r.URL.Query().Get("interval")]
		if err != nil || interval == 0 {
			writeError(w, http.StatusBadRequest, "invalid incident interval")
			return
		}
		f.OpenedFrom = opened.UTC()
		f.OpenedBefore = opened.Add(interval)
		if interval == 24*time.Hour {
			f.OpenedBefore = opened.In(userLocation(r)).AddDate(0, 0, 1)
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
	list, total, err := s.Store.ListIncidents(r.Context(), f)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list incidents")
		return
	}
	writePage(w, list, total, limit, offset)
}

func parseIncidentDates(filter *store.ListIncidentsFilter, from, through string, location *time.Location) bool {
	if from != "" {
		start, err := time.ParseInLocation(time.DateOnly, from, location)
		if err != nil {
			return false
		}
		filter.OpenedFrom = start
	}
	if through != "" {
		end, err := time.ParseInLocation(time.DateOnly, through, location)
		if err != nil || end.Before(filter.OpenedFrom) {
			return false
		}
		filter.OpenedBefore = end.AddDate(0, 0, 1)
	}
	return true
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

func (s *Server) HandlePutIncidentDescription(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var req struct {
		Description *string `json:"description"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Description == nil {
		writeError(w, http.StatusBadRequest, "description is required")
		return
	}
	description, err := s.Store.UpdateIncidentDescription(r.Context(), id, *req.Description)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "incident not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save incident description")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"description": description})
}

type incidentUpdateRequest struct {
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
	var req incidentUpdateRequest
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
		if errors.Is(err, store.ErrInvalidIncidentUpdateStatus) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to create update")
		return
	}
	writeJSON(w, http.StatusCreated, u)
}

func (s *Server) HandlePutIncidentUpdate(w http.ResponseWriter, r *http.Request) {
	incidentID, updateID, err := parseIncidentUpdateIDs(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid incident or update id")
		return
	}
	var req incidentUpdateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	update, err := s.Store.EditIncidentUpdate(r.Context(), incidentID, updateID, req.Status, req.Message)
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "editable incident update not found")
	case errors.Is(err, store.ErrInvalidIncidentUpdateStatus):
		writeError(w, http.StatusBadRequest, err.Error())
	case err != nil:
		writeError(w, http.StatusInternalServerError, "failed to save update")
	default:
		writeJSON(w, http.StatusOK, update)
	}
}

func (s *Server) HandleDeleteIncidentUpdate(w http.ResponseWriter, r *http.Request) {
	incidentID, updateID, err := parseIncidentUpdateIDs(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid incident or update id")
		return
	}
	err = s.Store.DeleteIncidentUpdate(r.Context(), incidentID, updateID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "editable incident update not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete update")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func parseIncidentUpdateIDs(r *http.Request) (int64, int64, error) {
	incidentID, err := parseIDParam(r)
	if err != nil {
		return 0, 0, err
	}
	updateID, err := strconv.ParseInt(chi.URLParam(r, "updateID"), 10, 64)
	return incidentID, updateID, err
}
