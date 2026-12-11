package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/secretbox"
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
	AgentID     *int64
	Name        string
	Triggers    []string
	ChannelIDs  []int64
	CooldownSec int
	Enabled     bool
}

// UpdateAlertRuleInput updates an alert rule.
type UpdateAlertRuleInput struct {
	AgentID     *int64
	Name        string
	Triggers    []string
	ChannelIDs  []int64
	CooldownSec int
	Enabled     bool
}

// ListAlertChannels returns all channels (config may contain secrets — redacted by API layer).
// SMTP passwords and sensitive webhook headers are opened when sealed at rest.
// ListAlertChannelsFilter pages the channels list.
type ListAlertChannelsFilter struct {
	Limit  int
	Offset int
}

func (s *Store) ListAlertChannels(ctx context.Context, f ListAlertChannelsFilter) ([]models.AlertChannel, int, error) {
	f.Limit, f.Offset = NormalizePage(f.Limit, f.Offset)
	var total int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM alert_channels`).Scan(&total); err != nil {
		return nil, 0, err
	}
	q := `SELECT id, type, name, config_json, created_at FROM alert_channels ORDER BY id`
	args := []any{}
	q, args = appendLimitOffset(q, args, f.Limit, f.Offset)
	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []models.AlertChannel
	for rows.Next() {
		c, err := s.scanAlertChannel(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if out == nil {
		out = []models.AlertChannel{}
	}
	return out, total, nil
}

// GetAlertChannel returns a channel by id.
func (s *Store) GetAlertChannel(ctx context.Context, id int64) (*models.AlertChannel, error) {
	row := s.DB.QueryRowContext(ctx, `
		SELECT id, type, name, config_json, created_at FROM alert_channels WHERE id = ?
	`, id)
	c, err := s.scanAlertChannel(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (s *Store) scanAlertChannel(row scannable) (models.AlertChannel, error) {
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
	opened, err := openAlertConfigJSON(s.secretsBox(), c.Type, c.ConfigJSON)
	if err != nil {
		return c, err
	}
	c.ConfigJSON = opened
	return c, nil
}

// CreateAlertChannel inserts a channel.
func (s *Store) CreateAlertChannel(ctx context.Context, in CreateAlertChannelInput) (*models.AlertChannel, error) {
	typ := strings.ToLower(strings.TrimSpace(in.Type))
	if !models.IsAlertChannelType(typ) {
		return nil, fmt.Errorf("unsupported channel type %q", typ)
	}
	name := strings.TrimSpace(in.Name)
	cfg := in.Config
	if len(cfg) == 0 {
		cfg = json.RawMessage(`{}`)
	}
	if !json.Valid(cfg) {
		return nil, fmt.Errorf("config must be valid json")
	}
	sealed, err := sealAlertConfigJSON(s.secretsBox(), typ, string(cfg))
	if err != nil {
		return nil, err
	}
	id, err := s.DB.ExecInsertID(ctx, `
		INSERT INTO alert_channels (type, name, config_json) VALUES (?, ?, ?)
	`, typ, name, sealed)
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
	if !models.IsAlertChannelType(typ) {
		return nil, fmt.Errorf("unsupported channel type %q", typ)
	}
	cfg := in.Config
	if len(cfg) == 0 {
		cfg = json.RawMessage(`{}`)
	}
	if !json.Valid(cfg) {
		return nil, fmt.Errorf("config must be valid json")
	}
	sealed, err := sealAlertConfigJSON(s.secretsBox(), typ, string(cfg))
	if err != nil {
		return nil, err
	}
	_, err = s.DB.ExecContext(ctx, `
		UPDATE alert_channels SET type = ?, name = ?, config_json = ? WHERE id = ?
	`, typ, strings.TrimSpace(in.Name), sealed, id)
	if err != nil {
		return nil, err
	}
	return s.GetAlertChannel(ctx, id)
}

// ReencryptAlertChannelSecrets seals plaintext SMTP passwords and sensitive webhook
// headers when a KEK is configured. Safe on every startup; returns rows rewritten.
func (s *Store) ReencryptAlertChannelSecrets(ctx context.Context) (int, error) {
	box := s.secretsBox()
	if !box.Enabled() {
		return 0, nil
	}
	rows, err := s.DB.QueryContext(ctx, `
		SELECT id, type, config_json FROM alert_channels
	`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	type row struct {
		id     int64
		typ    string
		config string
	}
	var pending []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.typ, &r.config); err != nil {
			return 0, err
		}
		needs, err := alertConfigNeedsSeal(r.typ, r.config)
		if err != nil {
			return 0, err
		}
		if needs {
			pending = append(pending, r)
		}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	n := 0
	for _, r := range pending {
		sealed, err := sealAlertConfigJSON(box, r.typ, r.config)
		if err != nil {
			return n, err
		}
		if sealed == r.config {
			continue
		}
		res, err := s.DB.ExecContext(ctx, `
			UPDATE alert_channels SET config_json = ? WHERE id = ? AND config_json = ?
		`, sealed, r.id, r.config)
		if err != nil {
			return n, err
		}
		affected, _ := res.RowsAffected()
		n += int(affected)
	}
	return n, nil
}

func sealAlertConfigJSON(box *secretbox.Box, typ, configJSON string) (string, error) {
	if !box.Enabled() || strings.TrimSpace(configJSON) == "" {
		return configJSON, nil
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(configJSON), &m); err != nil {
		return "", fmt.Errorf("alert config: %w", err)
	}
	if m == nil {
		return configJSON, nil
	}
	if err := sealAlertConfigMap(box, typ, m); err != nil {
		return "", err
	}
	out, err := json.Marshal(m)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func openAlertConfigJSON(box *secretbox.Box, typ, configJSON string) (string, error) {
	if strings.TrimSpace(configJSON) == "" {
		return configJSON, nil
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(configJSON), &m); err != nil {
		return "", err
	}
	if m == nil {
		return configJSON, nil
	}
	if err := openAlertConfigMap(box, typ, m); err != nil {
		return "", err
	}
	out, err := json.Marshal(m)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func sealAlertConfigMap(box *secretbox.Box, typ string, m map[string]any) error {
	for _, field := range models.AlertChannelSecretFields(typ) {
		v, ok := m[field].(string)
		if !ok || v == "" || secretbox.IsSealed(v) {
			continue
		}
		sealed, err := box.Seal(v)
		if err != nil {
			return err
		}
		m[field] = sealed
	}
	if typ == models.AlertChannelWebhook {
		headers, ok := m["headers"].(map[string]any)
		if !ok {
			return nil
		}
		for k, v := range headers {
			s, ok := v.(string)
			if !ok || s == "" || secretbox.IsSealed(s) || !models.SensitiveWebhookHeader(k) {
				continue
			}
			sealed, err := box.Seal(s)
			if err != nil {
				return err
			}
			headers[k] = sealed
		}
	}
	return nil
}

func openAlertConfigMap(box *secretbox.Box, typ string, m map[string]any) error {
	for _, field := range models.AlertChannelSecretFields(typ) {
		v, ok := m[field].(string)
		if !ok || v == "" {
			continue
		}
		plain, err := box.Open(v)
		if err != nil {
			return err
		}
		m[field] = plain
	}
	if typ == models.AlertChannelWebhook {
		headers, ok := m["headers"].(map[string]any)
		if !ok {
			return nil
		}
		for k, v := range headers {
			s, ok := v.(string)
			if !ok || s == "" || !models.SensitiveWebhookHeader(k) {
				continue
			}
			plain, err := box.Open(s)
			if err != nil {
				return err
			}
			headers[k] = plain
		}
	}
	return nil
}

func alertConfigNeedsSeal(typ, configJSON string) (bool, error) {
	if strings.TrimSpace(configJSON) == "" {
		return false, nil
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(configJSON), &m); err != nil {
		return false, err
	}
	if m == nil {
		return false, nil
	}
	for _, field := range models.AlertChannelSecretFields(typ) {
		if v, ok := m[field].(string); ok && v != "" && !secretbox.IsSealed(v) {
			return true, nil
		}
	}
	if typ == models.AlertChannelWebhook {
		headers, ok := m["headers"].(map[string]any)
		if !ok {
			return false, nil
		}
		for k, v := range headers {
			s, ok := v.(string)
			if ok && s != "" && !secretbox.IsSealed(s) && models.SensitiveWebhookHeader(k) {
				return true, nil
			}
		}
	}
	return false, nil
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
// ListAlertRulesFilter pages the rules list.
type ListAlertRulesFilter struct {
	Limit           int
	Offset          int
	AgentID         *int64
	AgentHealthOnly bool
}

func (s *Store) ListAlertRules(ctx context.Context, f ListAlertRulesFilter) ([]models.AlertRule, int, error) {
	f.Limit, f.Offset = NormalizePage(f.Limit, f.Offset)
	where := ""
	args := []any{}
	if f.AgentHealthOnly || f.AgentID != nil {
		where = ` WHERE triggers_json = '["agent_health"]'`
		if f.AgentID != nil {
			where += ` AND (agent_id = ? OR agent_id IS NULL)`
			args = append(args, *f.AgentID)
		}
	}
	var total int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM alert_rules`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	q := `
		SELECT id, name, triggers_json, channel_ids_json, cooldown_sec, enabled, created_at, agent_id
		FROM alert_rules` + where + ` ORDER BY id`
	q, args = appendLimitOffset(q, args, f.Limit, f.Offset)
	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []models.AlertRule
	for rows.Next() {
		r, err := scanAlertRule(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if out == nil {
		out = []models.AlertRule{}
	}
	return out, total, nil
}

// GetAlertRule returns a rule by id.
func (s *Store) GetAlertRule(ctx context.Context, id int64) (*models.AlertRule, error) {
	row := s.DB.QueryRowContext(ctx, `
		SELECT id, name, triggers_json, channel_ids_json, cooldown_sec, enabled, created_at, agent_id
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
	if err := row.Scan(&r.ID, &r.Name, &r.TriggersJSON, &r.ChannelIDsJSON, &r.CooldownSec, &enabled, &created, &r.AgentID); err != nil {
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

func encodeRuleJSON(triggers []string, channelIDs []int64, agentID *int64) (string, string, error) {
	if triggers == nil {
		triggers = []string{}
	}
	if channelIDs == nil {
		channelIDs = []int64{}
	}
	if (agentID != nil || slices.Contains(triggers, models.TriggerAgentHealth)) && (len(triggers) != 1 || triggers[0] != models.TriggerAgentHealth) {
		return "", "", fmt.Errorf("agent health must be the only trigger in an agent health rule")
	}
	for _, t := range triggers {
		switch t {
		case models.TriggerDown, models.TriggerMinor, models.TriggerRecovery, models.TriggerSSLWarn, models.TriggerSSLCrit, models.TriggerAgentHealth:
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
	tj, cj, err := encodeRuleJSON(in.Triggers, in.ChannelIDs, in.AgentID)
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
	id, err := s.DB.ExecInsertID(ctx, `
		INSERT INTO alert_rules (name, triggers_json, channel_ids_json, cooldown_sec, enabled, agent_id)
		VALUES (?, ?, ?, ?, ?, ?)
	`, strings.TrimSpace(in.Name), tj, cj, cooldown, enabled, in.AgentID)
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
	tj, cj, err := encodeRuleJSON(in.Triggers, in.ChannelIDs, in.AgentID)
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
		UPDATE alert_rules SET name = ?, triggers_json = ?, channel_ids_json = ?, cooldown_sec = ?, enabled = ?, agent_id = ?
		WHERE id = ?
	`, strings.TrimSpace(in.Name), tj, cj, cooldown, enabled, in.AgentID, id)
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
	all, _, err := s.ListAlertRules(ctx, ListAlertRulesFilter{})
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

// ListAlertEventsFilter filters delivery history rows.
type ListAlertEventsFilter struct {
	Limit     int
	Offset    int
	Status    string
	ChannelID *int64
	RuleID    *int64
}

func (f ListAlertEventsFilter) eventsWhere(args []any) (string, []any) {
	q := ` WHERE 1=1`
	if f.Status != "" {
		q += ` AND status = ?`
		args = append(args, f.Status)
	}
	if f.ChannelID != nil {
		q += ` AND channel_id = ?`
		args = append(args, *f.ChannelID)
	}
	if f.RuleID != nil {
		q += ` AND rule_id = ?`
		args = append(args, *f.RuleID)
	}
	return q, args
}

// ListAlertEvents returns alert_events newest-first and the total matching count.
func (s *Store) ListAlertEvents(ctx context.Context, f ListAlertEventsFilter) ([]models.AlertEvent, int, error) {
	f.Limit, f.Offset = NormalizePage(f.Limit, f.Offset)

	countArgs := []any{}
	where, countArgs := f.eventsWhere(countArgs)
	var total int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM alert_events`+where, countArgs...).Scan(&total); err != nil {
		return nil, 0, err
	}

	listArgs := []any{}
	where, listArgs = f.eventsWhere(listArgs)
	q := `
		SELECT id, dedupe_key, rule_id, channel_id, status, detail, created_at
		FROM alert_events` + where + ` ORDER BY created_at DESC, id DESC`
	q, listArgs = appendLimitOffset(q, listArgs, f.Limit, f.Offset)

	rows, err := s.DB.QueryContext(ctx, q, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]models.AlertEvent, 0)
	for rows.Next() {
		ev, err := scanAlertEvent(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, ev)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

func scanAlertEvent(row scannable) (models.AlertEvent, error) {
	var ev models.AlertEvent
	var ruleID, channelID sql.NullInt64
	var detail sql.NullString
	var created string
	if err := row.Scan(&ev.ID, &ev.DedupeKey, &ruleID, &channelID, &ev.Status, &detail, &created); err != nil {
		return ev, err
	}
	if ruleID.Valid {
		id := ruleID.Int64
		ev.RuleID = &id
	}
	if channelID.Valid {
		id := channelID.Int64
		ev.ChannelID = &id
	}
	if detail.Valid {
		ev.Detail = detail.String
	}
	t, err := parseTime(created)
	if err != nil {
		return ev, err
	}
	ev.CreatedAt = t
	return ev, nil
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

func (s *Store) TryInsertAgentHealthDelivery(ctx context.Context, dedupeKey string, channelID int64, ruleID *int64) (bool, error) {
	res, err := s.DB.ExecContext(ctx, `
		INSERT INTO alert_events (dedupe_key, channel_id, status, rule_id)
		SELECT ?, id, 'pending', (SELECT id FROM alert_rules WHERE id = ?) FROM alert_channels WHERE id = ?
		ON CONFLICT (dedupe_key) DO NOTHING
	`, dedupeKey, ruleID, channelID)
	if err != nil {
		return false, err
	}
	count, err := res.RowsAffected()
	return count > 0, err
}

// InsertAlertEvent inserts a delivery row (used for manual test sends; ruleID may be nil).
func (s *Store) InsertAlertEvent(ctx context.Context, dedupeKey string, ruleID, channelID *int64, status, detail string) error {
	var ruleArg any
	if ruleID != nil {
		ruleArg = *ruleID
	}
	var channelArg any
	if channelID != nil {
		channelArg = *channelID
	}
	_, err := s.DB.ExecContext(ctx, `
		INSERT INTO alert_events (dedupe_key, rule_id, channel_id, status, detail)
		VALUES (?, ?, ?, ?, ?)
	`, dedupeKey, ruleArg, channelArg, status, detail)
	return err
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
