package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/alerts"
	"github.com/omidfarhang/status-omid-dev/internal/logutil"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

type alertChannelWriteRequest struct {
	Type   string          `json:"type"`
	Name   string          `json:"name"`
	Config json.RawMessage `json:"config"`
}

type alertRuleWriteRequest struct {
	AgentID     *int64   `json:"agent_id"`
	Name        string   `json:"name"`
	Triggers    []string `json:"triggers"`
	ChannelIDs  []int64  `json:"channel_ids"`
	CooldownSec int      `json:"cooldown_sec"`
	Enabled     *bool    `json:"enabled"`
}

// HandleListAlertChannels lists channels with secrets redacted.
// Optional limit/offset paginate; omit limit for the full set.
func (s *Server) HandleListAlertChannels(w http.ResponseWriter, r *http.Request) {
	limit, offset := parsePageParams(r)
	list, total, err := s.Store.ListAlertChannels(r.Context(), store.ListAlertChannelsFilter{Limit: limit, Offset: offset})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list channels")
		return
	}
	out := make([]models.AlertChannel, 0, len(list))
	for _, ch := range list {
		out = append(out, alerts.RedactChannelConfig(ch))
	}
	writePage(w, out, total, limit, offset)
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

// HandleTestAlertChannel sends a test notification through a channel.
func (s *Server) HandleTestAlertChannel(w http.ResponseWriter, r *http.Request) {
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

	name := strings.TrimSpace(ch.Name)
	if name == "" {
		name = fmt.Sprintf("channel #%d", ch.ID)
	}
	subject := fmt.Sprintf("[TEST] %s", name)
	text := fmt.Sprintf("Trigger: test\nChannel: %s (id=%d)\nThis is a test notification from Status.\n", name, ch.ID)
	payload := map[string]any{
		"trigger":      "test",
		"check_id":     0,
		"check_name":   "",
		"summary":      "Test notification",
		"message":      text,
		"incident_id":  0,
		"text":         subject,
		"channel_id":   ch.ID,
		"channel_name": name,
	}

	sendErr := alerts.Send(r.Context(), ch.Type, ch.ConfigJSON, alerts.Message{
		Subject:   subject,
		Text:      text,
		Trigger:   "test",
		CheckID:   0,
		CheckName: "",
		Summary:   "Test notification",
		Payload:   payload,
	})

	status := "sent"
	detail := ""
	if sendErr != nil {
		status = "error"
		detail = logutil.Scrub(sendErr.Error())
	}
	dedupeKey := fmt.Sprintf("test:%d:%d", ch.ID, time.Now().UnixNano())
	channelID := ch.ID
	if err := s.Store.InsertAlertEvent(r.Context(), dedupeKey, nil, &channelID, status, detail); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to record test event")
		return
	}

	out := map[string]string{"status": status}
	if detail != "" {
		out["detail"] = detail
	}
	writeJSON(w, http.StatusOK, out)
}

// HandleListAlertEvents returns recent delivery history enriched for the UI.
// Optional limit/offset paginate; omit limit for the full set.
func (s *Server) HandleListAlertEvents(w http.ResponseWriter, r *http.Request) {
	limit, offset := parsePageParams(r)
	f := store.ListAlertEventsFilter{Limit: limit, Offset: offset}
	if v := r.URL.Query().Get("status"); v != "" {
		f.Status = v
	}
	if v := r.URL.Query().Get("channel_id"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid channel_id")
			return
		}
		f.ChannelID = &id
	}
	if v := r.URL.Query().Get("rule_id"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid rule_id")
			return
		}
		f.RuleID = &id
	}

	list, total, err := s.Store.ListAlertEvents(r.Context(), f)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list alert events")
		return
	}

	channels, _, err := s.Store.ListAlertChannels(r.Context(), store.ListAlertChannelsFilter{})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list channels")
		return
	}
	rules, _, err := s.Store.ListAlertRules(r.Context(), store.ListAlertRulesFilter{})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list rules")
		return
	}
	channelNames := make(map[int64]string, len(channels))
	for _, ch := range channels {
		channelNames[ch.ID] = ch.Name
	}
	ruleNames := make(map[int64]string, len(rules))
	for _, rule := range rules {
		ruleNames[rule.ID] = rule.Name
	}

	out := make([]models.AlertEventView, 0, len(list))
	for _, ev := range list {
		view := models.AlertEventView{
			ID:        ev.ID,
			Status:    ev.Status,
			Detail:    ev.Detail,
			CreatedAt: ev.CreatedAt,
			RuleID:    ev.RuleID,
			ChannelID: ev.ChannelID,
		}
		if ev.RuleID != nil {
			view.RuleName = ruleNames[*ev.RuleID]
		}
		if ev.ChannelID != nil {
			view.ChannelName = channelNames[*ev.ChannelID]
		}
		view.Trigger, view.CheckID = parseAlertDedupeKey(ev.DedupeKey)
		out = append(out, view)
	}
	writePage(w, out, total, limit, offset)
}

func parseAlertDedupeKey(key string) (trigger string, checkID *int64) {
	parts := strings.Split(key, ":")
	if len(parts) == 0 {
		return "", nil
	}
	trigger = parts[0]
	if trigger == "test" {
		return trigger, nil
	}
	if trigger == models.TriggerAgentHealth {
		return trigger, nil
	}
	if len(parts) < 2 {
		return trigger, nil
	}
	id, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return trigger, nil
	}
	return trigger, &id
}

// HandleListAlertRules lists rules.
// Optional limit/offset paginate; omit limit for the full set.
func (s *Server) HandleListAlertRules(w http.ResponseWriter, r *http.Request) {
	limit, offset := parsePageParams(r)
	filter := store.ListAlertRulesFilter{Limit: limit, Offset: offset}
	if raw := r.URL.Query().Get("agent_id"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			writeError(w, http.StatusBadRequest, "invalid agent id")
			return
		}
		filter.AgentID = &id
	}
	list, total, err := s.Store.ListAlertRules(r.Context(), filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list rules")
		return
	}
	writePage(w, list, total, limit, offset)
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
		AgentID:     req.AgentID,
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
		AgentID:     req.AgentID,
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
