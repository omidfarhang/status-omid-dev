package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
)

// CreateAlertChannelInput creates an alert channel.
type CreateAlertChannelInput struct {
	Type   string
	Name   string
	Config json.RawMessage
}

// UpdateAlertChannelInput updates an alert channel.
type UpdateAlertChannelInput struct {
	Type   string
	Name   string
	Config json.RawMessage
}

// CreateAlertRuleInput creates an alert rule.
type CreateAlertRuleInput struct {
	Name        string
	Triggers    []string
	ChannelIDs  []int64
	CooldownSec int
	Enabled     bool
}

// UpdateAlertRuleInput updates an alert rule.
type UpdateAlertRuleInput struct {
	Name        string
	Triggers    []string
	ChannelIDs  []int64
	CooldownSec int
	Enabled     bool
}

// ListAlertChannels returns all channels (config may contain secrets — redacted by API layer).
func (s *Store) ListAlertChannels(ctx context.Context) ([]models.AlertChannel, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT id, type, name, config_json, created_at FROM alert_channels ORDER BY id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.AlertChannel
	for rows.Next() {
		c, err := scanAlertChannel(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// GetAlertChannel returns a channel by id.
func (s *Store) GetAlertChannel(ctx context.Context, id int64) (*models.AlertChannel, error) {
	row := s.DB.QueryRowContext(ctx, `
		SELECT id, type, name, config_json, created_at FROM alert_channels WHERE id = ?
	`, id)
	c, err := scanAlertChannel(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func scanAlertChannel(row scannable) (models.AlertChannel, error) {
	var c models.AlertChannel
	var created string
	if err := row.Scan(&c.ID, &c.Type, &c.Name, &c.ConfigJSON, &created); err != nil {
		return c, err
	}
	t, err := parseTime(created)
	if err != nil {
		return c, err
	}
	c.CreatedAt = t
	return c, nil
}

// CreateAlertChannel inserts a channel.
func (s *Store) CreateAlertChannel(ctx context.Context, in CreateAlertChannelInput) (*models.AlertChannel, error) {
	typ := strings.ToLower(strings.TrimSpace(in.Type))
	if typ != models.AlertChannelSMTP && typ != models.AlertChannelWebhook {
		return nil, fmt.Errorf("type must be smtp or webhook")
	}
	name := strings.TrimSpace(in.Name)
	cfg := in.Config
	if len(cfg) == 0 {
		cfg = json.RawMessage(`{}`)
	}
	if !json.Valid(cfg) {
		return nil, fmt.Errorf("config must be valid json")
	}
	res, err := s.DB.ExecContext(ctx, `
		INSERT INTO alert_channels (type, name, config_json) VALUES (?, ?, ?)
	`, typ, name, string(cfg))
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return s.GetAlertChannel(ctx, id)
}

// UpdateAlertChannel updates a channel.
func (s *Store) UpdateAlertChannel(ctx context.Context, id int64, in UpdateAlertChannelInput) (*models.AlertChannel, error) {
	if _, err := s.GetAlertChannel(ctx, id); err != nil {
		return nil, err
	}
	typ := strings.ToLower(strings.TrimSpace(in.Type))
	if typ != models.AlertChannelSMTP && typ != models.AlertChannelWebhook {
		return nil, fmt.Errorf("type must be smtp or webhook")
	}
	cfg := in.Config
	if len(cfg) == 0 {
		cfg = json.RawMessage(`{}`)
	}
	if !json.Valid(cfg) {
		return nil, fmt.Errorf("config must be valid json")
	}
	_, err := s.DB.ExecContext(ctx, `
		UPDATE alert_channels SET type = ?, name = ?, config_json = ? WHERE id = ?
	`, typ, strings.TrimSpace(in.Name), string(cfg), id)
	if err != nil {
		return nil, err
	}
	return s.GetAlertChannel(ctx, id)
}

// DeleteAlertChannel deletes a channel.
func (s *Store) DeleteAlertChannel(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM alert_channels WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// ListAlertRules returns all rules.
func (s *Store) ListAlertRules(ctx context.Context) ([]models.AlertRule, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT id, name, triggers_json, channel_ids_json, cooldown_sec, enabled, created_at
		FROM alert_rules ORDER BY id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.AlertRule
	for rows.Next() {
		r, err := scanAlertRule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetAlertRule returns a rule by id.
func (s *Store) GetAlertRule(ctx context.Context, id int64) (*models.AlertRule, error) {
	row := s.DB.QueryRowContext(ctx, `
		SELECT id, name, triggers_json, channel_ids_json, cooldown_sec, enabled, created_at
		FROM alert_rules WHERE id = ?
	`, id)
	r, err := scanAlertRule(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

func scanAlertRule(row scannable) (models.AlertRule, error) {
	var r models.AlertRule
	var enabled int
	var created string
	if err := row.Scan(&r.ID, &r.Name, &r.TriggersJSON, &r.ChannelIDsJSON, &r.CooldownSec, &enabled, &created); err != nil {
		return r, err
	}
	r.Enabled = enabled == 1
	t, err := parseTime(created)
	if err != nil {
		return r, err
	}
	r.CreatedAt = t
	_ = json.Unmarshal([]byte(r.TriggersJSON), &r.Triggers)
	_ = json.Unmarshal([]byte(r.ChannelIDsJSON), &r.ChannelIDs)
	if r.Triggers == nil {
		r.Triggers = []string{}
	}
	if r.ChannelIDs == nil {
		r.ChannelIDs = []int64{}
	}
	return r, nil
}

func encodeRuleJSON(triggers []string, channelIDs []int64) (string, string, error) {
	if triggers == nil {
		triggers = []string{}
	}
	if channelIDs == nil {
		channelIDs = []int64{}
	}
	for _, t := range triggers {
		switch t {
		case models.TriggerDown, models.TriggerRecovery, models.TriggerSSLWarn, models.TriggerSSLCrit:
		default:
			return "", "", fmt.Errorf("unknown trigger %q", t)
		}
	}
	tj, err := json.Marshal(triggers)
	if err != nil {
		return "", "", err
	}
	cj, err := json.Marshal(channelIDs)
	if err != nil {
		return "", "", err
	}
	return string(tj), string(cj), nil
}

// CreateAlertRule inserts a rule.
func (s *Store) CreateAlertRule(ctx context.Context, in CreateAlertRuleInput) (*models.AlertRule, error) {
	tj, cj, err := encodeRuleJSON(in.Triggers, in.ChannelIDs)
	if err != nil {
		return nil, err
	}
	cooldown := in.CooldownSec
	if cooldown <= 0 {
		cooldown = 300
	}
	enabled := 0
	if in.Enabled {
		enabled = 1
	}
	// Default enabled=true when creating if not explicitly false — callers set Enabled.
	res, err := s.DB.ExecContext(ctx, `
		INSERT INTO alert_rules (name, triggers_json, channel_ids_json, cooldown_sec, enabled)
		VALUES (?, ?, ?, ?, ?)
	`, strings.TrimSpace(in.Name), tj, cj, cooldown, enabled)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return s.GetAlertRule(ctx, id)
}

// UpdateAlertRule updates a rule.
func (s *Store) UpdateAlertRule(ctx context.Context, id int64, in UpdateAlertRuleInput) (*models.AlertRule, error) {
	if _, err := s.GetAlertRule(ctx, id); err != nil {
		return nil, err
	}
	tj, cj, err := encodeRuleJSON(in.Triggers, in.ChannelIDs)
	if err != nil {
		return nil, err
	}
	cooldown := in.CooldownSec
	if cooldown <= 0 {
		cooldown = 300
	}
	enabled := 0
	if in.Enabled {
		enabled = 1
	}
	_, err = s.DB.ExecContext(ctx, `
		UPDATE alert_rules SET name = ?, triggers_json = ?, channel_ids_json = ?, cooldown_sec = ?, enabled = ?
		WHERE id = ?
	`, strings.TrimSpace(in.Name), tj, cj, cooldown, enabled, id)
	if err != nil {
		return nil, err
	}
	return s.GetAlertRule(ctx, id)
}

// DeleteAlertRule deletes a rule.
func (s *Store) DeleteAlertRule(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM alert_rules WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// ListEnabledAlertRules returns enabled rules.
func (s *Store) ListEnabledAlertRules(ctx context.Context) ([]models.AlertRule, error) {
	all, err := s.ListAlertRules(ctx)
	if err != nil {
		return nil, err
	}
	var out []models.AlertRule
	for _, r := range all {
		if r.Enabled {
			out = append(out, r)
		}
	}
	return out, nil
}

// TryInsertAlertEvent inserts an event if dedupe_key is new. Returns inserted=false on duplicate.
func (s *Store) TryInsertAlertEvent(ctx context.Context, dedupeKey string, ruleID, channelID int64, status, detail string) (bool, error) {
	res, err := s.DB.ExecContext(ctx, `
		INSERT OR IGNORE INTO alert_events (dedupe_key, rule_id, channel_id, status, detail)
		VALUES (?, ?, ?, ?, ?)
	`, dedupeKey, ruleID, channelID, status, detail)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// RecentAlertEventExists reports whether a matching dedupe_key prefix was written within since.
// Used for cooldown on repeating triggers (SSL warn/crit).
func (s *Store) RecentAlertEventExists(ctx context.Context, keyPrefix string, since time.Time) (bool, error) {
	var id int64
	err := s.DB.QueryRowContext(ctx, `
		SELECT id FROM alert_events
		WHERE dedupe_key LIKE ? AND created_at >= ?
		ORDER BY created_at DESC LIMIT 1
	`, keyPrefix+"%", formatTime(since)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// UpdateAlertEventStatus updates status/detail for an existing dedupe key.
func (s *Store) UpdateAlertEventStatus(ctx context.Context, dedupeKey, status, detail string) error {
	_, err := s.DB.ExecContext(ctx, `
		UPDATE alert_events SET status = ?, detail = ? WHERE dedupe_key = ?
	`, status, detail, dedupeKey)
	return err
}
