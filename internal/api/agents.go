package api

import (
	"errors"
	"net/http"

	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

// HandleListAgents lists local and remote agents.
func (s *Server) HandleListAgents(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListAgents(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list agents")
		return
	}
	if list == nil {
		list = []models.Agent{}
	}
	writeJSON(w, http.StatusOK, list)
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
	writeJSON(w, http.StatusOK, a)
}
