package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

// HandlePublicStatus returns the GitHub Status–like public payload (no auth).
func (s *Server) HandlePublicStatus(w http.ResponseWriter, r *http.Request) {
	if s.Store == nil {
		writeError(w, http.StatusInternalServerError, "store not configured")
		return
	}
	payload, err := s.Store.PublicStatus(r.Context(), time.Now().UTC())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load public status")
		return
	}
	needs, _ := s.Auth.NeedsSetup(r.Context())
	payload.SetupNeeded = needs
	if needs && len(payload.Components) == 0 {
		payload.Message = "Monitoring is being configured."
	}
	writeJSON(w, http.StatusOK, payload)
}

// HandleGetStatusPage returns admin status-page config (auth required).
func (s *Server) HandleGetStatusPage(w http.ResponseWriter, r *http.Request) {
	if s.Store == nil {
		writeError(w, http.StatusInternalServerError, "store not configured")
		return
	}
	cfg, err := s.Store.GetStatusPageConfig(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load status page")
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

type putStatusPageRequest struct {
	Title    string  `json:"title"`
	Blurb    string  `json:"blurb"`
	CheckIDs []int64 `json:"check_ids"`
}

// HandlePutStatusPage updates title, blurb, and selected checks (auth required).
func (s *Server) HandlePutStatusPage(w http.ResponseWriter, r *http.Request) {
	if s.Store == nil {
		writeError(w, http.StatusInternalServerError, "store not configured")
		return
	}
	var req putStatusPageRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	if req.CheckIDs == nil {
		req.CheckIDs = []int64{}
	}
	cfg, err := s.Store.UpdateStatusPageConfig(r.Context(), models.StatusPageConfig{
		Title:    req.Title,
		Blurb:    req.Blurb,
		CheckIDs: req.CheckIDs,
	})
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "check not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to save status page")
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}
