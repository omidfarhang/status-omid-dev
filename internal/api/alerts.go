package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/omidfarhang/status-omid-dev/internal/alerts"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

type alertChannelWriteRequest struct {
	Type   string          `json:"type"`
	Name   string          `json:"name"`
	Config json.RawMessage `json:"config"`
}

type alertRuleWriteRequest struct {
	Name        string   `json:"name"`
	Triggers    []string `json:"triggers"`
	ChannelIDs  []int64  `json:"channel_ids"`
	CooldownSec int      `json:"cooldown_sec"`
	Enabled     *bool    `json:"enabled"`
}

// HandleListAlertChannels lists channels with secrets redacted.
func (s *Server) HandleListAlertChannels(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListAlertChannels(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list channels")
		return
	}
	out := make([]models.AlertChannel, 0, len(list))
	for _, ch := range list {
		out = append(out, alerts.RedactChannelConfig(ch))
	}
	writeJSON(w, http.StatusOK, out)
}

// HandleCreateAlertChannel creates a channel.
func (s *Server) HandleCreateAlertChannel(w http.ResponseWriter, r *http.Request) {
	var req alertChannelWriteRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	ch, err := s.Store.CreateAlertChannel(r.Context(), store.CreateAlertChannelInput{
		Type:   req.Type,
		Name:   req.Name,
		Config: req.Config,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, alerts.RedactChannelConfig(*ch))
}

// HandleGetAlertChannel returns one channel (redacted).
func (s *Server) HandleGetAlertChannel(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ch, err := s.Store.GetAlertChannel(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "channel not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load channel")
		return
	}
	writeJSON(w, http.StatusOK, alerts.RedactChannelConfig(*ch))
}

// HandleUpdateAlertChannel updates a channel, preserving blank passwords.
func (s *Server) HandleUpdateAlertChannel(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	existing, err := s.Store.GetAlertChannel(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "channel not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load channel")
		return
	}
	var req alertChannelWriteRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	typ := strings.TrimSpace(req.Type)
	if typ == "" {
		typ = existing.Type
	}
	cfg, err := alerts.MergeChannelConfig(existing.ConfigJSON, req.Config, typ)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid config")
		return
	}
	ch, err := s.Store.UpdateAlertChannel(r.Context(), id, store.UpdateAlertChannelInput{
		Type:   typ,
		Name:   req.Name,
		Config: cfg,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, alerts.RedactChannelConfig(*ch))
}

// HandleDeleteAlertChannel deletes a channel.
func (s *Server) HandleDeleteAlertChannel(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if err := s.Store.DeleteAlertChannel(r.Context(), id); errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "channel not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete channel")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// HandleListAlertRules lists rules.
func (s *Server) HandleListAlertRules(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListAlertRules(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list rules")
		return
	}
	if list == nil {
		list = []models.AlertRule{}
	}
	writeJSON(w, http.StatusOK, list)
}

// HandleCreateAlertRule creates a rule (enabled by default).
func (s *Server) HandleCreateAlertRule(w http.ResponseWriter, r *http.Request) {
	var req alertRuleWriteRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	rule, err := s.Store.CreateAlertRule(r.Context(), store.CreateAlertRuleInput{
		Name:        req.Name,
		Triggers:    req.Triggers,
		ChannelIDs:  req.ChannelIDs,
		CooldownSec: req.CooldownSec,
		Enabled:     enabled,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, rule)
}

// HandleGetAlertRule returns one rule.
func (s *Server) HandleGetAlertRule(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	rule, err := s.Store.GetAlertRule(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "rule not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load rule")
		return
	}
	writeJSON(w, http.StatusOK, rule)
}

// HandleUpdateAlertRule updates a rule.
func (s *Server) HandleUpdateAlertRule(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var req alertRuleWriteRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	rule, err := s.Store.UpdateAlertRule(r.Context(), id, store.UpdateAlertRuleInput{
		Name:        req.Name,
		Triggers:    req.Triggers,
		ChannelIDs:  req.ChannelIDs,
		CooldownSec: req.CooldownSec,
		Enabled:     enabled,
	})
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "rule not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rule)
}

// HandleDeleteAlertRule deletes a rule.
func (s *Server) HandleDeleteAlertRule(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if err := s.Store.DeleteAlertRule(r.Context(), id); errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "rule not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete rule")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
