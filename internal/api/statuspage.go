package api

import (
	"errors"
	"net/http"
	"strconv"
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
	opts := store.PublicStatusOpts{
		Interval: r.URL.Query().Get("interval"),
		Window:   r.URL.Query().Get("window"),
	}
	if endRaw := r.URL.Query().Get("end"); endRaw != "" {
		if unix, err := strconv.ParseInt(endRaw, 10, 64); err == nil {
			opts.End = time.Unix(unix, 0).UTC()
		} else if t, err := time.Parse(time.RFC3339Nano, endRaw); err == nil {
			opts.End = t.UTC()
		} else if t, err := time.Parse(time.RFC3339, endRaw); err == nil {
			opts.End = t.UTC()
		} else {
			writeError(w, http.StatusBadRequest, "invalid end time")
			return
		}
	}
	payload, err := s.Store.PublicStatusWithOpts(r.Context(), time.Now().UTC(), opts)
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
	Title    string                    `json:"title"`
	Blurb    string                    `json:"blurb"`
	CheckIDs []int64                   `json:"check_ids"`
	Settings *models.StatusPageSettings `json:"settings"`
}

// HandlePutStatusPage updates title, blurb, settings, and selected checks (auth required).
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
	cfgIn := models.StatusPageConfig{
		Title:    req.Title,
		Blurb:    req.Blurb,
		CheckIDs: req.CheckIDs,
		Settings: models.DefaultStatusPageSettings(),
	}
	if req.Settings != nil {
		cfgIn.Settings = *req.Settings
	} else if existing, err := s.Store.GetStatusPageConfig(r.Context()); err == nil {
		cfgIn.Settings = existing.Settings
	}
	cfg, err := s.Store.UpdateStatusPageConfig(r.Context(), cfgIn)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "check not found")
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}
