package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

type checkWriteRequest struct {
	Name                   string          `json:"name"`
	Type                   string          `json:"type"`
	Config                 json.RawMessage `json:"config"`
	ConfigJSON             json.RawMessage `json:"config_json"`
	IntervalSec            int             `json:"interval_sec"`
	TimeoutMs              int             `json:"timeout_ms"`
	Retries                int             `json:"retries"`
	FailThreshold          int             `json:"fail_threshold"`
	IncidentLoggingEnabled *bool           `json:"incident_logging_enabled"`
	AgentIDs               []int64         `json:"agent_ids"`
	TeamID                 *int64          `json:"team_id"`
	ClearTeam              bool            `json:"clear_team"`
}

func (req *checkWriteRequest) configBytes() json.RawMessage {
	if len(req.Config) > 0 {
		return req.Config
	}
	return req.ConfigJSON
}

func (req *checkWriteRequest) defaults() {
	if req.IntervalSec == 0 {
		req.IntervalSec = 60
	}
	if req.TimeoutMs == 0 {
		req.TimeoutMs = 5000
	}
	if req.FailThreshold == 0 {
		req.FailThreshold = 3
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Type = strings.ToLower(strings.TrimSpace(req.Type))
}

// HandleListChecks lists checks, optionally filtered by state/type/agent_id.
// Optional window query (60m|6h|24h|7d|30d) attaches a mini status_strip per check.
// Optional limit/offset paginate; omit limit for the full accessible set.
func (s *Server) HandleListChecks(w http.ResponseWriter, r *http.Request) {
	limit, offset := parsePageParams(r)
	f := store.ListChecksFilter{
		State:  strings.ToLower(strings.TrimSpace(r.URL.Query().Get("state"))),
		Type:   strings.ToLower(strings.TrimSpace(r.URL.Query().Get("type"))),
		Limit:  limit,
		Offset: offset,
	}
	if v := r.URL.Query().Get("agent_id"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid agent_id")
			return
		}
		f.AgentID = &id
	}
	if u, ok := UserFromContext(r.Context()); ok && !u.IsAdmin() {
		f.ApplyTeamACL = true
		f.TeamIDs = u.TeamIDs
	}
	list, total, err := s.Store.ListChecks(r.Context(), f)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list checks")
		return
	}
	if window := strings.TrimSpace(r.URL.Query().Get("window")); window != "" {
		list, _, err = s.Store.AttachCheckStatusStrips(r.Context(), list, window, time.Now().In(userLocation(r)))
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load status strips")
			return
		}
	}
	writePage(w, list, total, limit, offset)
}

// HandleCreateCheck creates a check and assignments.
func (s *Server) HandleCreateCheck(w http.ResponseWriter, r *http.Request) {
	var req checkWriteRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	req.defaults()

	c, err := s.Store.CreateCheck(r.Context(), store.CreateCheckInput{
		Name:                   req.Name,
		Type:                   req.Type,
		Config:                 req.configBytes(),
		IntervalSec:            req.IntervalSec,
		TimeoutMs:              req.TimeoutMs,
		Retries:                req.Retries,
		FailThreshold:          req.FailThreshold,
		IncidentLoggingEnabled: req.IncidentLoggingEnabled,
		AgentIDs:               req.AgentIDs,
		TeamID:                 req.TeamID,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if s.Scheduler != nil {
		s.Scheduler.NotifyChange()
	}
	writeJSON(w, http.StatusCreated, c)
}

func parseStatsOptions(w http.ResponseWriter, r *http.Request) (store.CheckStatsOpts, bool) {
	opts := store.CheckStatsOpts{Location: userLocation(r), Window: strings.TrimSpace(r.URL.Query().Get("window"))}
	var err error
	if raw := r.URL.Query().Get("end"); raw != "" {
		opts.End, err = time.Parse(time.RFC3339, raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid end (RFC3339)")
			return opts, false
		}
	}
	if fromStr := strings.TrimSpace(r.URL.Query().Get("from")); fromStr != "" {
		from, err := time.Parse(time.RFC3339, fromStr)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid from (RFC3339)")
			return opts, false
		}
		opts.From = from
	}
	if toStr := strings.TrimSpace(r.URL.Query().Get("to")); toStr != "" {
		to, err := time.Parse(time.RFC3339, toStr)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid to (RFC3339)")
			return opts, false
		}
		opts.To = to
	}
	if (!opts.From.IsZero() || !opts.To.IsZero()) && (opts.From.IsZero() || opts.To.IsZero()) {
		writeError(w, http.StatusBadRequest, "from and to are both required for a custom range")
		return opts, false
	}
	if !opts.From.IsZero() && !opts.To.IsZero() {
		opts.Window = "custom"
	}
	return opts, true
}

// HandleGetCheck returns check detail.
// Query: window=1h|3h|6h|24h|1d|7d|30d|90d|1y with optional end, or from=&to= (RFC3339) for a custom range.
func (s *Server) HandleGetCheck(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	opts, ok := parseStatsOptions(w, r)
	if !ok {
		return
	}
	detail, err := s.Store.GetCheckDetail(r.Context(), id, opts)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "check not found")
		return
	}
	if err != nil {
		if opts.Window == "custom" {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load check")
		return
	}
	if !s.requireResourceAccess(w, r, detail.Check.TeamID) {
		return
	}
	detail.RetentionDays = s.Store.RetentionDays(r.Context(), s.Cfg.RetentionDays)
	writeJSON(w, http.StatusOK, detail)
}

// HandleUpdateCheck updates a check.
func (s *Server) HandleUpdateCheck(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var req checkWriteRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	req.defaults()

	c, err := s.Store.UpdateCheck(r.Context(), id, store.UpdateCheckInput{
		Name:                   req.Name,
		Type:                   req.Type,
		Config:                 req.configBytes(),
		IntervalSec:            req.IntervalSec,
		TimeoutMs:              req.TimeoutMs,
		Retries:                req.Retries,
		FailThreshold:          req.FailThreshold,
		IncidentLoggingEnabled: req.IncidentLoggingEnabled,
		AgentIDs:               req.AgentIDs,
		TeamID:                 req.TeamID,
		ClearTeam:              req.ClearTeam,
	})
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "check not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if s.Scheduler != nil {
		s.Scheduler.NotifyChange()
	}
	writeJSON(w, http.StatusOK, c)
}

// HandleDeleteCheck deletes a check.
func (s *Server) HandleDeleteCheck(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if err := s.Store.DeleteCheck(r.Context(), id); errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "check not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete check")
		return
	}
	if s.Scheduler != nil {
		s.Scheduler.NotifyChange()
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// HandleListCheckResults returns recent results for a check.
func (s *Server) HandleListCheckResults(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	c, err := s.Store.GetCheck(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "check not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load check")
		return
	}
	if !s.requireResourceAccess(w, r, c.TeamID) {
		return
	}
	limit := 50
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			limit = n
		}
	}
	list, err := s.Store.ListResultsForCheck(r.Context(), id, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list results")
		return
	}
	if list == nil {
		list = []models.Result{}
	}
	writeJSON(w, http.StatusOK, list)
}

func parseIDParam(r *http.Request) (int64, error) {
	return strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
}
