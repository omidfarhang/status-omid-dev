package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/store"
)

type muteRequest struct {
	MuteUntil *string `json:"mute_until"`
}

// HandleMuteCheck sets mute_until on a check and reevaluates state to maintenance.
func (s *Server) HandleMuteCheck(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var req muteRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	if req.MuteUntil == nil || *req.MuteUntil == "" {
		writeError(w, http.StatusBadRequest, "mute_until is required")
		return
	}
	until, err := time.Parse(time.RFC3339Nano, *req.MuteUntil)
	if err != nil {
		until, err = time.Parse(time.RFC3339, *req.MuteUntil)
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "mute_until must be RFC3339")
		return
	}
	until = until.UTC()
	if !until.After(time.Now().UTC()) {
		writeError(w, http.StatusBadRequest, "mute_until must be in the future")
		return
	}
	if err := s.Store.SetMuteUntil(r.Context(), id, &until); errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "check not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to set mute")
		return
	}
	if s.Scheduler != nil {
		_ = s.Scheduler.ReevaluateCheck(r.Context(), id)
	}
	detail, err := s.Store.GetCheckDetail(r.Context(), id, store.CheckStatsOpts{})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load check")
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

// HandleUnmuteCheck clears mute_until and reevaluates state.
func (s *Server) HandleUnmuteCheck(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if err := s.Store.SetMuteUntil(r.Context(), id, nil); errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "check not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to clear mute")
		return
	}
	if s.Scheduler != nil {
		_ = s.Scheduler.ReevaluateCheck(r.Context(), id)
	}
	detail, err := s.Store.GetCheckDetail(r.Context(), id, store.CheckStatsOpts{})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load check")
		return
	}
	writeJSON(w, http.StatusOK, detail)
}
