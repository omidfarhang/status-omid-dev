package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

type checkWriteRequest struct {
	Name          string          `json:"name"`
	Type          string          `json:"type"`
	Config        json.RawMessage `json:"config"`
	ConfigJSON    json.RawMessage `json:"config_json"`
	IntervalSec   int             `json:"interval_sec"`
	TimeoutMs     int             `json:"timeout_ms"`
	Retries       int             `json:"retries"`
	FailThreshold int             `json:"fail_threshold"`
	AgentIDs      []int64         `json:"agent_ids"`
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

// HandleListChecks lists all checks.
func (s *Server) HandleListChecks(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListChecks(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list checks")
		return
	}
	if list == nil {
		list = []models.Check{}
	}
	writeJSON(w, http.StatusOK, list)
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
		Name:          req.Name,
		Type:          req.Type,
		Config:        req.configBytes(),
		IntervalSec:   req.IntervalSec,
		TimeoutMs:     req.TimeoutMs,
		Retries:       req.Retries,
		FailThreshold: req.FailThreshold,
		AgentIDs:      req.AgentIDs,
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

// HandleGetCheck returns check detail.
func (s *Server) HandleGetCheck(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	detail, err := s.Store.GetCheckDetail(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "check not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load check")
		return
	}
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
		Name:          req.Name,
		Type:          req.Type,
		Config:        req.configBytes(),
		IntervalSec:   req.IntervalSec,
		TimeoutMs:     req.TimeoutMs,
		Retries:       req.Retries,
		FailThreshold: req.FailThreshold,
		AgentIDs:      req.AgentIDs,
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
	if _, err := s.Store.GetCheck(r.Context(), id); errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "check not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load check")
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
