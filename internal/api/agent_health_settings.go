package api

import (
	"errors"
	"net/http"

	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

func (s *Server) HandleGetAgentHealthSettings(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid agent id")
		return
	}
	settings, err := s.Store.GetAgentHealthSettings(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "agent not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load health settings")
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

func (s *Server) HandlePutAgentHealthSettings(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid agent id")
		return
	}
	var input models.AgentHealthSettings
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid health settings")
		return
	}
	settings, err := s.Store.UpdateAgentHealthSettings(r.Context(), id, input)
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
	writeJSON(w, http.StatusOK, settings)
}
