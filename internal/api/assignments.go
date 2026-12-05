package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/omidfarhang/status-omid-dev/internal/store"
)

type checkAssignmentsRequest struct {
	AgentIDs []int64 `json:"agent_ids"`
}

type agentAssignmentsRequest struct {
	CheckIDs []int64 `json:"check_ids"`
}

type bulkAssignmentsRequest struct {
	CheckIDs []int64 `json:"check_ids"`
	AgentIDs []int64 `json:"agent_ids"`
	Op       string  `json:"op"`
}

// HandlePutCheckAssignments replaces assignees for one check.
func (s *Server) HandlePutCheckAssignments(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	c, err := s.Store.GetCheck(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "check not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load check")
		return
	}
	if !s.requireResourceAccess(w, r, c.TeamID) {
		return
	}

	var req checkAssignmentsRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	updated, err := s.Store.SetCheckAssignments(r.Context(), id, req.AgentIDs)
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
	writeJSON(w, http.StatusOK, updated)
}

// HandlePutAgentAssignments replaces which checks are assigned to one agent.
func (s *Server) HandlePutAgentAssignments(w http.ResponseWriter, r *http.Request) {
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

	var req agentAssignmentsRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	if req.CheckIDs == nil {
		req.CheckIDs = []int64{}
	}
	updated, err := s.Store.SetAgentAssignments(r.Context(), id, req.CheckIDs)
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
	decorateAgentVersion(updated)
	writeJSON(w, http.StatusOK, updated)
}

// HandleBulkAssignments assigns or detaches the cartesian product of checks × agents.
func (s *Server) HandleBulkAssignments(w http.ResponseWriter, r *http.Request) {
	var req bulkAssignmentsRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	op := store.AssignmentOp(strings.ToLower(strings.TrimSpace(req.Op)))
	if err := s.Store.BulkAssignments(r.Context(), req.CheckIDs, req.AgentIDs, op); err != nil {
		msg := err.Error()
		if strings.Contains(msg, "not found") {
			writeError(w, http.StatusNotFound, msg)
			return
		}
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	if s.Scheduler != nil {
		s.Scheduler.NotifyChange()
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
