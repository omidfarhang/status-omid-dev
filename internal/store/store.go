package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/auth"
	"github.com/omidfarhang/status-omid-dev/internal/db"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/probes"
	"github.com/omidfarhang/status-omid-dev/internal/secretbox"
)

// Store wraps the main database (SQLite or Postgres).
type Store struct {
	DB *db.DB
	// PublicURL is an optional fallback used when settings.public_url is empty
	// (e.g. to absolutize /media URLs for agent status pages).
	PublicURL string
	// Secrets envelope-encrypts agent token_secret and alert channel secrets at rest when configured.
	Secrets *secretbox.Box
}

func (s *Store) secretsBox() *secretbox.Box {
	if s != nil && s.Secrets != nil {
		return s.Secrets
	}
	return &secretbox.Box{}
}

var (
	ErrNotFound    = errors.New("not found")
	ErrNotAssigned = errors.New("check not assigned to agent")
	ErrLocalAgent  = errors.New("cannot modify built-in local agent")
)

func parseTime(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05.000Z",
		"2006-01-02 15:04:05",
	} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("parse time %q", s)
}

func nullTime(ns sql.NullString) (*time.Time, error) {
	if !ns.Valid || ns.String == "" {
		return nil, nil
	}
	t, err := parseTime(ns.String)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}

// LocalAgentID returns the built-in local agent id.
func (s *Store) LocalAgentID(ctx context.Context) (int64, error) {
	var id int64
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM agents WHERE slug = 'local'`).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	return id, err
}

const agentSelectCols = `id, name, slug, labels_json, version, last_seen, online, probe_address, control_direction, control_address, config_version, team_id, created_at`

// ListAgentsFilter filters and pages the agents list.
type ListAgentsFilter struct {
	Online       *bool
	Limit        int
	Offset       int
	ApplyTeamACL bool
	TeamIDs      []int64
}

// ListAgents returns agents matching the filter (with assigned check ids) and the total matching count.
func (s *Store) ListAgents(ctx context.Context, f ListAgentsFilter) ([]models.Agent, int, error) {
	f.Limit, f.Offset = NormalizePage(f.Limit, f.Offset)

	where := ` WHERE 1=1`
	args := []any{}
	where, args = appendTeamACL(where, args, f.ApplyTeamACL, f.TeamIDs, "team_id")
	if f.Online != nil {
		where += " AND online = ?"
		online := 0
		if *f.Online {
			online = 1
		}
		args = append(args, online)
	}

	var total int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM agents`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	q := `SELECT ` + agentSelectCols + ` FROM agents` + where +
		` ORDER BY CASE WHEN slug = 'local' THEN 0 ELSE 1 END, name`
	q, args = appendLimitOffset(q, args, f.Limit, f.Offset)

	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []models.Agent
	for rows.Next() {
		a, err := scanAgent(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if out == nil {
		out = []models.Agent{}
	}
	agentIDs := make([]int64, len(out))
	for i := range out {
		agentIDs[i] = out[i].ID
	}
	byAgent, err := s.agentAssignedCheckIDsByAgentIDs(ctx, agentIDs)
	if err != nil {
		return nil, 0, err
	}
	for i := range out {
		ids := byAgent[out[i].ID]
		if ids == nil {
			ids = []int64{}
		}
		out[i].AssignedCheckIDs = ids
	}
	return out, total, nil
}

type scannable interface {
	Scan(dest ...any) error
}

func scanAgent(row scannable) (models.Agent, error) {
	var a models.Agent
	var slug, version, lastSeen, probe, controlAddr sql.NullString
	var teamID sql.NullInt64
	var online int
	var created string
	if err := row.Scan(
		&a.ID, &a.Name, &slug, &a.LabelsJSON, &version, &lastSeen, &online, &probe,
		&a.ControlDirection, &controlAddr, &a.ConfigVersion, &teamID, &created,
	); err != nil {
		return a, err
	}
	if slug.Valid {
		a.Slug = &slug.String
	}
	if version.Valid {
		a.Version = &version.String
	}
	t, err := nullTime(lastSeen)
	if err != nil {
		return a, err
	}
	a.LastSeen = t
	a.Online = online == 1
	if probe.Valid {
		a.ProbeAddress = &probe.String
	}
	if controlAddr.Valid && controlAddr.String != "" {
		a.ControlAddress = &controlAddr.String
	}
	a.ControlDirection = NormalizeControlDirection(a.ControlDirection)
	if teamID.Valid {
		id := teamID.Int64
		a.TeamID = &id
	}
	ct, err := parseTime(created)
	if err != nil {
		return a, err
	}
	a.CreatedAt = ct
	if a.LabelsJSON == "" {
		a.LabelsJSON = "{}"
	}
	return a, nil
}

// NormalizeControlDirection returns a valid direction; empty/unknown → default (main_to_agent).
func NormalizeControlDirection(raw string) string {
	switch strings.TrimSpace(raw) {
	case models.ControlDirectionAgentToMain:
		return models.ControlDirectionAgentToMain
	case models.ControlDirectionMainToAgent, "":
		return models.ControlDirectionMainToAgent
	default:
		return models.DefaultControlDirection
	}
}

func validateControlFields(direction string, controlAddress *string) (dir string, addr any, err error) {
	dir = NormalizeControlDirection(direction)
	var trimmed string
	if controlAddress != nil {
		trimmed = strings.TrimSpace(*controlAddress)
	}
	if dir == models.ControlDirectionMainToAgent {
		if trimmed == "" {
			return "", nil, fmt.Errorf("control_address is required when control_direction is main_to_agent")
		}
		return dir, trimmed, nil
	}
	if trimmed == "" {
		return dir, nil, nil
	}
	return dir, trimmed, nil
}

// GetAgent returns one agent by id.
func (s *Store) GetAgent(ctx context.Context, id int64) (*models.Agent, error) {
	row := s.DB.QueryRowContext(ctx, `
		SELECT `+agentSelectCols+`
		FROM agents WHERE id = ?
	`, id)
	a, err := scanAgent(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	ids, err := s.agentAssignedCheckIDs(ctx, id)
	if err != nil {
		return nil, err
	}
	a.AssignedCheckIDs = ids
	return &a, nil
}

// CreateAgentInput creates a remote agent.
type CreateAgentInput struct {
	Name             string
	LabelsJSON       string
	ProbeAddress     *string
	ControlDirection string
	ControlAddress   *string
	TeamID           *int64
}

// CreateAgent inserts a remote agent and returns it with a plaintext enrollment token.
func (s *Store) CreateAgent(ctx context.Context, in CreateAgentInput) (*models.Agent, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, fmt.Errorf("name is required")
	}
	labels := strings.TrimSpace(in.LabelsJSON)
	if labels == "" {
		labels = "{}"
	}
	if !json.Valid([]byte(labels)) {
		return nil, fmt.Errorf("labels_json must be valid json")
	}
	var probe any
	if in.ProbeAddress != nil {
		p := strings.TrimSpace(*in.ProbeAddress)
		if p != "" {
			probe = p
		}
	}
	dir, controlAddr, err := validateControlFields(in.ControlDirection, in.ControlAddress)
	if err != nil {
		return nil, err
	}

	token, hash, err := newAgentToken()
	if err != nil {
		return nil, err
	}
	tokenSecret, err := s.secretsBox().Seal(token)
	if err != nil {
		return nil, err
	}

	var team any
	if in.TeamID != nil {
		team = *in.TeamID
	}
	id, err := s.DB.ExecInsertID(ctx, `
		INSERT INTO agents (name, labels_json, probe_address, control_direction, control_address, token_hash, token_secret, online, team_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, 0, ?)
	`, name, labels, probe, dir, controlAddr, hash, tokenSecret, team)
	if err != nil {
		return nil, err
	}
	a, err := s.GetAgent(ctx, id)
	if err != nil {
		return nil, err
	}
	a.Token = token
	return a, nil
}

// UpdateAgentInput patches agent metadata.
type UpdateAgentInput struct {
	Name             string
	LabelsJSON       string
	ProbeAddress     *string
	ControlDirection string
	ControlAddress   *string
	TeamID           *int64
	ClearTeam        bool
}

// UpdateAgent updates name, labels, probe address, and control settings.
func (s *Store) UpdateAgent(ctx context.Context, id int64, in UpdateAgentInput) (*models.Agent, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, fmt.Errorf("name is required")
	}
	labels := strings.TrimSpace(in.LabelsJSON)
	if labels == "" {
		labels = "{}"
	}
	if !json.Valid([]byte(labels)) {
		return nil, fmt.Errorf("labels_json must be valid json")
	}
	var probe any
	if in.ProbeAddress != nil {
		p := strings.TrimSpace(*in.ProbeAddress)
		if p != "" {
			probe = p
		}
	}
	dir, controlAddr, err := validateControlFields(in.ControlDirection, in.ControlAddress)
	if err != nil {
		return nil, err
	}

	prev, err := s.GetAgent(ctx, id)
	if err != nil {
		return nil, err
	}
	prevProbe := ""
	if prev.ProbeAddress != nil {
		prevProbe = *prev.ProbeAddress
	}
	newProbe := ""
	if probe != nil {
		newProbe = probe.(string)
	}

	var sources []int64
	if prevProbe != newProbe {
		sources, err = s.sourceAgentIDsForReachabilityTarget(ctx, id)
		if err != nil {
			return nil, err
		}
	}

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var team any
	if in.ClearTeam {
		team = nil
	} else if in.TeamID != nil {
		team = *in.TeamID
	} else if prev.TeamID != nil {
		team = *prev.TeamID
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE agents SET name = ?, labels_json = ?, probe_address = ?, control_direction = ?, control_address = ?, team_id = ?
		WHERE id = ?
	`, name, labels, probe, dir, controlAddr, team, id)
	if err != nil {
		return nil, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return nil, ErrNotFound
	}

	if err := bumpConfigVersionsTx(ctx, tx, sources); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetAgent(ctx, id)
}

// DeleteAgent removes a remote agent. The built-in local agent cannot be deleted.
func (s *Store) DeleteAgent(ctx context.Context, id int64) error {
	a, err := s.GetAgent(ctx, id)
	if err != nil {
		return err
	}
	if a.Slug != nil && *a.Slug == "local" {
		return ErrLocalAgent
	}

	checkIDs, err := s.agentAssignedCheckIDs(ctx, id)
	if err != nil {
		return err
	}

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx, `DELETE FROM agents WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}

	// Bump config_version for remaining assignees of checks this agent left.
	var remaining []int64
	for _, checkID := range checkIDs {
		rows, err := tx.QueryContext(ctx, `SELECT agent_id FROM check_assignments WHERE check_id = ?`, checkID)
		if err != nil {
			return err
		}
		for rows.Next() {
			var aid int64
			if err := rows.Scan(&aid); err != nil {
				rows.Close()
				return err
			}
			remaining = append(remaining, aid)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
	}
	if err := bumpConfigVersionsTx(ctx, tx, remaining); err != nil {
		return err
	}
	return tx.Commit()
}

// RotateAgentToken issues a new enrollment token for a remote agent.
func (s *Store) RotateAgentToken(ctx context.Context, id int64) (*models.Agent, error) {
	a, err := s.GetAgent(ctx, id)
	if err != nil {
		return nil, err
	}
	if a.Slug != nil && *a.Slug == "local" {
		return nil, ErrLocalAgent
	}

	token, hash, err := newAgentToken()
	if err != nil {
		return nil, err
	}
	tokenSecret, err := s.secretsBox().Seal(token)
	if err != nil {
		return nil, err
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE agents SET token_hash = ?, token_secret = ? WHERE id = ?`, hash, tokenSecret, id)
	if err != nil {
		return nil, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return nil, ErrNotFound
	}
	a, err = s.GetAgent(ctx, id)
	if err != nil {
		return nil, err
	}
	a.Token = token
	return a, nil
}

// GetAgentByTokenHash resolves an agent by its hashed enrollment token.
func (s *Store) GetAgentByTokenHash(ctx context.Context, tokenHash string) (*models.Agent, error) {
	if tokenHash == "" {
		return nil, ErrNotFound
	}
	row := s.DB.QueryRowContext(ctx, `
		SELECT `+agentSelectCols+`
		FROM agents WHERE token_hash = ?
	`, tokenHash)
	a, err := scanAgent(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// GetAgentTokenSecret returns the plaintext enrollment token for main→agent dialing.
// Empty when the agent was enrolled before token_secret existed and has not been rotated.
func (s *Store) GetAgentTokenSecret(ctx context.Context, id int64) (string, error) {
	var secret sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT token_secret FROM agents WHERE id = ?`, id).Scan(&secret)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if !secret.Valid || secret.String == "" {
		return "", nil
	}
	return s.secretsBox().Open(secret.String)
}

// ReencryptAgentTokenSecrets seals any plaintext token_secret values when a KEK is configured.
// Safe to call on every startup; returns the number of rows rewritten.
func (s *Store) ReencryptAgentTokenSecrets(ctx context.Context) (int, error) {
	box := s.secretsBox()
	if !box.Enabled() {
		return 0, nil
	}
	rows, err := s.DB.QueryContext(ctx, `
		SELECT id, token_secret FROM agents
		WHERE token_secret IS NOT NULL AND token_secret != ''
	`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	type row struct {
		id     int64
		secret string
	}
	var pending []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.secret); err != nil {
			return 0, err
		}
		if secretbox.IsSealed(r.secret) {
			continue
		}
		pending = append(pending, r)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	n := 0
	for _, r := range pending {
		sealed, err := box.Seal(r.secret)
		if err != nil {
			return n, err
		}
		res, err := s.DB.ExecContext(ctx, `
			UPDATE agents SET token_secret = ? WHERE id = ? AND token_secret = ?
		`, sealed, r.id, r.secret)
		if err != nil {
			return n, err
		}
		affected, _ := res.RowsAffected()
		n += int(affected)
	}
	return n, nil
}

// ListMainToAgentAgents returns remote agents that main should dial.
func (s *Store) ListMainToAgentAgents(ctx context.Context) ([]models.Agent, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT `+agentSelectCols+`
		FROM agents
		WHERE control_direction = ?
		  AND (slug IS NULL OR slug != 'local')
		  AND control_address IS NOT NULL
		  AND trim(control_address) != ''
		ORDER BY id
	`, models.ControlDirectionMainToAgent)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.Agent
	for rows.Next() {
		a, err := scanAgent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// TouchAgentHeartbeat marks an agent online and updates last_seen / version.
func (s *Store) TouchAgentHeartbeat(ctx context.Context, id int64, version string) error {
	return s.ApplyAgentHello(ctx, id, version, nil, nil)
}

// ApplyAgentHello records heartbeat fields and optionally merges labels/capabilities from hello.
// When labels is non-nil, keys are merged into labels_json (agent wins on conflict).
// Capabilities are stored under the "capabilities" key as a JSON array.
func (s *Store) ApplyAgentHello(ctx context.Context, id int64, version string, labels map[string]string, capabilities []string) error {
	now := formatTime(time.Now().UTC())
	var ver any
	if strings.TrimSpace(version) != "" {
		ver = strings.TrimSpace(version)
	}

	if labels == nil && capabilities == nil {
		res, err := s.DB.ExecContext(ctx, `
			UPDATE agents SET online = 1, last_seen = ?, version = COALESCE(?, version) WHERE id = ?
		`, now, ver, id)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return ErrNotFound
		}
		return nil
	}

	a, err := s.GetAgent(ctx, id)
	if err != nil {
		return err
	}
	merged := map[string]any{}
	_ = json.Unmarshal([]byte(a.LabelsJSON), &merged)
	if merged == nil {
		merged = map[string]any{}
	}
	for k, v := range labels {
		if strings.TrimSpace(k) == "" {
			continue
		}
		merged[k] = v
	}
	if capabilities != nil {
		caps := make([]any, 0, len(capabilities))
		for _, c := range capabilities {
			c = strings.TrimSpace(c)
			if c != "" {
				caps = append(caps, c)
			}
		}
		merged["capabilities"] = caps
	}
	b, err := json.Marshal(merged)
	if err != nil {
		return err
	}
	res, err := s.DB.ExecContext(ctx, `
		UPDATE agents SET online = 1, last_seen = ?, version = COALESCE(?, version), labels_json = ? WHERE id = ?
	`, now, ver, string(b), id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// MarkAgentsOffline sets online=0 for non-local agents whose last_seen is before `before`
// (or never seen). Returns the agent IDs that transitioned to offline.
func (s *Store) MarkAgentsOffline(ctx context.Context, before time.Time) ([]int64, error) {
	cutoff := formatTime(before.UTC())
	rows, err := s.DB.QueryContext(ctx, `
		SELECT id FROM agents
		WHERE online = 1
		  AND (slug IS NULL OR slug != 'local')
		  AND (last_seen IS NULL OR last_seen < ?)
	`, cutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, nil
	}

	for _, id := range ids {
		if _, err := s.DB.ExecContext(ctx, `UPDATE agents SET online = 0 WHERE id = ?`, id); err != nil {
			return nil, err
		}
	}
	return ids, nil
}

// AgentConfigSnapshot is the full config view an agent should cache.
type AgentConfigSnapshot struct {
	ConfigVersion int64                        `json:"config_version"`
	Checks        []models.Check               `json:"checks"`
	StatusPage    models.AgentStatusPageConfig `json:"status_page"`
	HealthConfig  *models.AgentHealthConfig    `json:"health_config,omitempty"`
}

// AgentConfigSnapshot returns config_version plus assigned checks for an agent.
// Agent-reachability checks are enriched with the target's probe_address so agents
// can execute icmp/tcp/http without looking up other agents.
// Status-page branding blanks are resolved from instance settings and media URLs
// are absolutized against public_url, which also provides the fallback page URL.
func (s *Store) AgentConfigSnapshot(ctx context.Context, agentID int64) (*AgentConfigSnapshot, error) {
	a, err := s.GetAgent(ctx, agentID)
	if err != nil {
		return nil, err
	}
	checks, err := s.ListAssignedChecksForAgent(ctx, agentID)
	if err != nil {
		return nil, err
	}
	if checks == nil {
		checks = []models.Check{}
	}
	for i := range checks {
		enriched, err := s.EnrichCheckForExecution(ctx, checks[i])
		if err != nil {
			return nil, err
		}
		checks[i] = enriched
	}
	sp, err := s.GetAgentStatusPageConfig(ctx, agentID)
	if err != nil {
		return nil, err
	}
	resolved := s.resolveAgentStatusPage(ctx, *sp)
	settings, err := s.GetAgentHealthSettings(ctx, agentID)
	if err != nil {
		return nil, err
	}
	var health *models.AgentHealthConfig
	if settings != nil {
		health = &settings.AgentHealthConfig
		health.DefaultHTTPSURL = resolved.MainPublicURL
	}
	return &AgentConfigSnapshot{
		ConfigVersion: a.ConfigVersion,
		Checks:        checks,
		StatusPage:    resolved,
		HealthConfig:  health,
	}, nil
}

// BumpAllAgentConfigVersions increments config_version for every agent.
func (s *Store) BumpAllAgentConfigVersions(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE agents SET config_version = config_version + 1`)
	return err
}

// EnrichCheckForExecution resolves agent_reachability configs against the target's probe_address.
// Other check types are returned unchanged.
func (s *Store) EnrichCheckForExecution(ctx context.Context, c models.Check) (models.Check, error) {
	if c.Type != models.CheckTypeAgentReachability {
		return c, nil
	}
	var cfg struct {
		TargetAgentID int64 `json:"target_agent_id"`
	}
	if err := json.Unmarshal([]byte(c.ConfigJSON), &cfg); err != nil {
		return c, fmt.Errorf("invalid agent_reachability config: %w", err)
	}
	if cfg.TargetAgentID == 0 {
		return c, fmt.Errorf("target_agent_id is required")
	}
	target, err := s.GetAgent(ctx, cfg.TargetAgentID)
	if err != nil {
		return c, fmt.Errorf("target agent %d: %w", cfg.TargetAgentID, err)
	}
	if target.ProbeAddress == nil || strings.TrimSpace(*target.ProbeAddress) == "" {
		return c, fmt.Errorf("target agent %d has no probe_address", cfg.TargetAgentID)
	}
	enriched, err := probes.EnrichReachabilityConfig(c.ConfigJSON, *target.ProbeAddress)
	if err != nil {
		return c, err
	}
	c.ConfigJSON = enriched
	return c, nil
}

// sourceAgentIDsForReachabilityTarget returns agents assigned to agent_reachability
// checks that target the given agent (so their config can be bumped).
func (s *Store) sourceAgentIDsForReachabilityTarget(ctx context.Context, targetAgentID int64) ([]int64, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT c.id, c.config_json, a.agent_id
		FROM checks c
		INNER JOIN check_assignments a ON a.check_id = c.id
		WHERE c.type = ?
	`, models.CheckTypeAgentReachability)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []int64
	for rows.Next() {
		var checkID, agentID int64
		var cfgJSON string
		if err := rows.Scan(&checkID, &cfgJSON, &agentID); err != nil {
			return nil, err
		}
		var cfg struct {
			TargetAgentID int64 `json:"target_agent_id"`
		}
		if err := json.Unmarshal([]byte(cfgJSON), &cfg); err != nil {
			continue
		}
		if cfg.TargetAgentID == targetAgentID {
			out = append(out, agentID)
		}
	}
	return uniqueIDs(out), rows.Err()
}

// ListCheckIDsAssignedToAgents returns distinct check IDs assigned to any of the given agents.
// Used by the offline sweeper to re-rollup affected checks to unknown when assignees go offline.
func (s *Store) ListCheckIDsAssignedToAgents(ctx context.Context, agentIDs []int64) ([]int64, error) {
	agentIDs = uniqueIDs(agentIDs)
	if len(agentIDs) == 0 {
		return nil, nil
	}
	placeholders := make([]string, len(agentIDs))
	args := make([]any, len(agentIDs))
	for i, id := range agentIDs {
		placeholders[i] = "?"
		args[i] = id
	}
	q := fmt.Sprintf(`
		SELECT DISTINCT check_id FROM check_assignments
		WHERE agent_id IN (%s)
		ORDER BY check_id
	`, strings.Join(placeholders, ","))
	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func newAgentToken() (plaintext, hash string, err error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", "", err
	}
	plaintext = hex.EncodeToString(raw)
	return plaintext, auth.HashToken(plaintext), nil
}

func (s *Store) agentAssignedCheckIDs(ctx context.Context, agentID int64) ([]int64, error) {
	byAgent, err := s.agentAssignedCheckIDsByAgentIDs(ctx, []int64{agentID})
	if err != nil {
		return nil, err
	}
	ids := byAgent[agentID]
	if ids == nil {
		ids = []int64{}
	}
	return ids, nil
}

// agentAssignedCheckIDsByAgentIDs loads assigned checks for many agents in one query.
func (s *Store) agentAssignedCheckIDsByAgentIDs(ctx context.Context, agentIDs []int64) (map[int64][]int64, error) {
	out := make(map[int64][]int64, len(agentIDs))
	for _, id := range agentIDs {
		out[id] = []int64{}
	}
	if len(agentIDs) == 0 {
		return out, nil
	}
	placeholders := make([]string, len(agentIDs))
	args := make([]any, len(agentIDs))
	for i, id := range agentIDs {
		placeholders[i] = "?"
		args[i] = id
	}
	rows, err := s.DB.QueryContext(ctx, fmt.Sprintf(`
		SELECT agent_id, check_id
		FROM check_assignments
		WHERE agent_id IN (%s)
		ORDER BY agent_id, check_id
	`, strings.Join(placeholders, ",")), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var agentID, checkID int64
		if err := rows.Scan(&agentID, &checkID); err != nil {
			return nil, err
		}
		out[agentID] = append(out[agentID], checkID)
	}
	return out, rows.Err()
}

// ListChecksFilter filters the checks list.
type ListChecksFilter struct {
	State        string // up | down | warn | unknown | maintenance | empty=all
	Type         string // http | tcp | ... | empty=all
	AgentID      *int64
	Limit        int
	Offset       int
	ApplyTeamACL bool
	TeamIDs      []int64
}

func (f ListChecksFilter) checksFromJoin() string {
	from := `FROM checks c`
	if f.AgentID != nil {
		from += ` INNER JOIN check_assignments ca ON ca.check_id = c.id AND ca.agent_id = ?`
	}
	return from
}

func (f ListChecksFilter) checksWhere(args []any) (string, []any) {
	where := ` WHERE 1=1`
	if f.AgentID != nil {
		args = append(args, *f.AgentID)
	}
	if f.State != "" {
		where += ` AND c.state = ?`
		args = append(args, f.State)
	}
	if f.Type != "" {
		where += ` AND c.type = ?`
		args = append(args, f.Type)
	}
	where, args = appendTeamACL(where, args, f.ApplyTeamACL, f.TeamIDs, "c.team_id")
	return where, args
}

// ListChecks returns checks with agent ids and the total matching count.
func (s *Store) ListChecks(ctx context.Context, f ListChecksFilter) ([]models.Check, int, error) {
	f.Limit, f.Offset = NormalizePage(f.Limit, f.Offset)

	from := f.checksFromJoin()
	countArgs := []any{}
	where, countArgs := f.checksWhere(countArgs)

	var total int
	countSQL := `SELECT COUNT(DISTINCT c.id) ` + from + where
	if err := s.DB.QueryRowContext(ctx, countSQL, countArgs...).Scan(&total); err != nil {
		return nil, 0, err
	}

	listArgs := []any{}
	where, listArgs = f.checksWhere(listArgs)
	q := `
		SELECT DISTINCT c.id, c.name, c.type, c.config_json, c.interval_sec, c.timeout_ms, c.retries, c.fail_threshold, c.incident_logging_enabled,
		       c.mute_until, c.state, c.team_id, c.created_at
		` + from + where + ` ORDER BY c.name`
	q, listArgs = appendLimitOffset(q, listArgs, f.Limit, f.Offset)

	rows, err := s.DB.QueryContext(ctx, q, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []models.Check
	for rows.Next() {
		c, err := scanCheck(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if out == nil {
		out = []models.Check{}
	}
	checkIDs := make([]int64, len(out))
	for i := range out {
		checkIDs[i] = out[i].ID
	}
	byCheck, err := s.checkAgentIDsByCheckIDs(ctx, checkIDs)
	if err != nil {
		return nil, 0, err
	}
	for i := range out {
		ids := byCheck[out[i].ID]
		if ids == nil {
			ids = []int64{}
		}
		out[i].AgentIDs = ids
	}
	return out, total, nil
}

func scanCheck(row scannable) (models.Check, error) {
	var c models.Check
	var mute sql.NullString
	var teamID sql.NullInt64
	var created string
	if err := row.Scan(
		&c.ID, &c.Name, &c.Type, &c.ConfigJSON, &c.IntervalSec, &c.TimeoutMs, &c.Retries, &c.FailThreshold, &c.IncidentLoggingEnabled,
		&mute, &c.State, &teamID, &created,
	); err != nil {
		return c, err
	}
	t, err := nullTime(mute)
	if err != nil {
		return c, err
	}
	c.MuteUntil = t
	if teamID.Valid {
		id := teamID.Int64
		c.TeamID = &id
	}
	ct, err := parseTime(created)
	if err != nil {
		return c, err
	}
	c.CreatedAt = ct
	if c.ConfigJSON == "" {
		c.ConfigJSON = "{}"
	}
	if c.State == "" {
		c.State = models.StateUnknown
	}
	return c, nil
}

func (s *Store) checkAgentIDs(ctx context.Context, checkID int64) ([]int64, error) {
	byCheck, err := s.checkAgentIDsByCheckIDs(ctx, []int64{checkID})
	if err != nil {
		return nil, err
	}
	ids := byCheck[checkID]
	if ids == nil {
		ids = []int64{}
	}
	return ids, nil
}

// checkAgentIDsByCheckIDs loads assignees for many checks in one query.
func (s *Store) checkAgentIDsByCheckIDs(ctx context.Context, checkIDs []int64) (map[int64][]int64, error) {
	out := make(map[int64][]int64, len(checkIDs))
	for _, id := range checkIDs {
		out[id] = []int64{}
	}
	if len(checkIDs) == 0 {
		return out, nil
	}
	placeholders := make([]string, len(checkIDs))
	args := make([]any, len(checkIDs))
	for i, id := range checkIDs {
		placeholders[i] = "?"
		args[i] = id
	}
	rows, err := s.DB.QueryContext(ctx, fmt.Sprintf(`
		SELECT check_id, agent_id
		FROM check_assignments
		WHERE check_id IN (%s)
		ORDER BY check_id, agent_id
	`, strings.Join(placeholders, ",")), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var checkID, agentID int64
		if err := rows.Scan(&checkID, &agentID); err != nil {
			return nil, err
		}
		out[checkID] = append(out[checkID], agentID)
	}
	return out, rows.Err()
}

// GetCheck returns a check by id.
func (s *Store) GetCheck(ctx context.Context, id int64) (*models.Check, error) {
	row := s.DB.QueryRowContext(ctx, `
		SELECT id, name, type, config_json, interval_sec, timeout_ms, retries, fail_threshold, incident_logging_enabled,
		       mute_until, state, team_id, created_at
		FROM checks WHERE id = ?
	`, id)
	c, err := scanCheck(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	ids, err := s.checkAgentIDs(ctx, id)
	if err != nil {
		return nil, err
	}
	c.AgentIDs = ids
	return &c, nil
}

// CreateCheckInput is used to create a check.
type CreateCheckInput struct {
	Name                   string
	Type                   string
	Config                 json.RawMessage
	IntervalSec            int
	TimeoutMs              int
	Retries                int
	FailThreshold          int
	IncidentLoggingEnabled *bool
	AgentIDs               []int64
	TeamID                 *int64
}

// CreateCheck inserts a check and assignments.
func (s *Store) CreateCheck(ctx context.Context, in CreateCheckInput) (*models.Check, error) {
	if err := validateCheckInput(in.Name, in.Type, in.Config, in.IntervalSec, in.TimeoutMs, in.Retries, in.FailThreshold, in.AgentIDs); err != nil {
		return nil, err
	}
	if err := s.validateReachabilityTarget(ctx, in.Type, in.Config); err != nil {
		return nil, err
	}
	cfg := string(in.Config)
	if cfg == "" {
		cfg = "{}"
	}

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var team any
	if in.TeamID != nil {
		team = *in.TeamID
	}
	id, err := tx.ExecInsertID(ctx, `
		INSERT INTO checks (name, type, config_json, interval_sec, timeout_ms, retries, fail_threshold, state, team_id, incident_logging_enabled)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, COALESCE(?, 1))
	`, in.Name, in.Type, cfg, in.IntervalSec, in.TimeoutMs, in.Retries, in.FailThreshold, models.StateUnknown, team, optionalFlag(in.IncidentLoggingEnabled))
	if err != nil {
		return nil, err
	}
	if err := setAssignmentsTx(ctx, tx, id, in.AgentIDs); err != nil {
		return nil, err
	}
	if err := bumpConfigVersionsTx(ctx, tx, in.AgentIDs); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetCheck(ctx, id)
}

// UpdateCheckInput updates a check.
type UpdateCheckInput struct {
	Name                   string
	Type                   string
	Config                 json.RawMessage
	IntervalSec            int
	TimeoutMs              int
	Retries                int
	FailThreshold          int
	IncidentLoggingEnabled *bool
	AgentIDs               []int64
	TeamID                 *int64
	ClearTeam              bool
}

// UpdateCheck replaces check fields and assignments.
func (s *Store) UpdateCheck(ctx context.Context, id int64, in UpdateCheckInput) (*models.Check, error) {
	if err := validateCheckInput(in.Name, in.Type, in.Config, in.IntervalSec, in.TimeoutMs, in.Retries, in.FailThreshold, in.AgentIDs); err != nil {
		return nil, err
	}
	if err := s.validateReachabilityTarget(ctx, in.Type, in.Config); err != nil {
		return nil, err
	}
	cfg := string(in.Config)
	if cfg == "" {
		cfg = "{}"
	}

	prev, err := s.GetCheck(ctx, id)
	if err != nil {
		return nil, err
	}
	prevIDs := prev.AgentIDs

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var team any
	if in.ClearTeam {
		team = nil
	} else if in.TeamID != nil {
		team = *in.TeamID
	} else if prev.TeamID != nil {
		team = *prev.TeamID
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE checks SET name = ?, type = ?, config_json = ?, interval_sec = ?, timeout_ms = ?,
		                 retries = ?, fail_threshold = ?, team_id = ?,
		                 incident_logging_enabled = COALESCE(?, incident_logging_enabled)
		WHERE id = ?
	`, in.Name, in.Type, cfg, in.IntervalSec, in.TimeoutMs, in.Retries, in.FailThreshold, team, optionalFlag(in.IncidentLoggingEnabled), id)
	if err != nil {
		return nil, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return nil, ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM check_assignments WHERE check_id = ?`, id); err != nil {
		return nil, err
	}
	if err := setAssignmentsTx(ctx, tx, id, in.AgentIDs); err != nil {
		return nil, err
	}
	affected := uniqueIDs(append(prevIDs, in.AgentIDs...))
	if err := bumpConfigVersionsTx(ctx, tx, affected); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetCheck(ctx, id)
}

func optionalFlag(value *bool) any {
	if value == nil {
		return nil
	}
	if *value {
		return 1
	}
	return 0
}

// DeleteCheck removes a check.
func (s *Store) DeleteCheck(ctx context.Context, id int64) error {
	prevIDs, err := s.checkAgentIDs(ctx, id)
	if err != nil {
		return err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx, `DELETE FROM checks WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	if err := bumpConfigVersionsTx(ctx, tx, prevIDs); err != nil {
		return err
	}
	return tx.Commit()
}

func setAssignmentsTx(ctx context.Context, tx *db.Tx, checkID int64, agentIDs []int64) error {
	for _, aid := range uniqueIDs(agentIDs) {
		var exists int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM agents WHERE id = ?`, aid).Scan(&exists); err != nil {
			return err
		}
		if exists == 0 {
			return fmt.Errorf("agent %d not found", aid)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO check_assignments (check_id, agent_id) VALUES (?, ?)`, checkID, aid); err != nil {
			return err
		}
	}
	return nil
}

// SetCheckAssignments replaces the agent list for a single check.
func (s *Store) SetCheckAssignments(ctx context.Context, checkID int64, agentIDs []int64) (*models.Check, error) {
	agentIDs = uniqueIDs(agentIDs)
	if len(agentIDs) == 0 {
		return nil, fmt.Errorf("at least one agent assignment is required")
	}
	prev, err := s.GetCheck(ctx, checkID)
	if err != nil {
		return nil, err
	}

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `DELETE FROM check_assignments WHERE check_id = ?`, checkID); err != nil {
		return nil, err
	}
	if err := setAssignmentsTx(ctx, tx, checkID, agentIDs); err != nil {
		return nil, err
	}
	affected := uniqueIDs(append(append([]int64{}, prev.AgentIDs...), agentIDs...))
	if err := bumpConfigVersionsTx(ctx, tx, affected); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetCheck(ctx, checkID)
}

// SetAgentAssignments replaces which checks are assigned to a single agent.
// Detaching the last assignee of any check is rejected.
func (s *Store) SetAgentAssignments(ctx context.Context, agentID int64, checkIDs []int64) (*models.Agent, error) {
	checkIDs = uniqueIDs(checkIDs)
	if _, err := s.GetAgent(ctx, agentID); err != nil {
		return nil, err
	}
	for _, cid := range checkIDs {
		if _, err := s.GetCheck(ctx, cid); err != nil {
			if errors.Is(err, ErrNotFound) {
				return nil, fmt.Errorf("check %d not found", cid)
			}
			return nil, err
		}
	}

	prevCheckIDs, err := s.agentAssignedCheckIDs(ctx, agentID)
	if err != nil {
		return nil, err
	}
	desired := map[int64]struct{}{}
	for _, id := range checkIDs {
		desired[id] = struct{}{}
	}
	prevSet := map[int64]struct{}{}
	for _, id := range prevCheckIDs {
		prevSet[id] = struct{}{}
	}

	var toAdd, toRemove []int64
	for _, id := range checkIDs {
		if _, ok := prevSet[id]; !ok {
			toAdd = append(toAdd, id)
		}
	}
	for _, id := range prevCheckIDs {
		if _, ok := desired[id]; !ok {
			toRemove = append(toRemove, id)
		}
	}

	if len(toRemove) > 0 {
		byCheck, err := s.checkAgentIDsByCheckIDs(ctx, toRemove)
		if err != nil {
			return nil, err
		}
		for _, cid := range toRemove {
			assignees := byCheck[cid]
			if len(assignees) <= 1 {
				return nil, fmt.Errorf("cannot detach agent from check %d: at least one agent assignment is required", cid)
			}
		}
	}

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	for _, cid := range toAdd {
		if _, err := tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO check_assignments (check_id, agent_id) VALUES (?, ?)
		`, cid, agentID); err != nil {
			return nil, err
		}
	}
	for _, cid := range toRemove {
		if _, err := tx.ExecContext(ctx, `
			DELETE FROM check_assignments WHERE check_id = ? AND agent_id = ?
		`, cid, agentID); err != nil {
			return nil, err
		}
	}
	if err := bumpConfigVersionsTx(ctx, tx, []int64{agentID}); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetAgent(ctx, agentID)
}

// AssignmentOp is assign or detach for bulk updates.
type AssignmentOp string

const (
	AssignmentOpAssign AssignmentOp = "assign"
	AssignmentOpDetach AssignmentOp = "detach"
)

// BulkAssignments adds or removes the cartesian product of check_ids × agent_ids.
func (s *Store) BulkAssignments(ctx context.Context, checkIDs, agentIDs []int64, op AssignmentOp) error {
	checkIDs = uniqueIDs(checkIDs)
	agentIDs = uniqueIDs(agentIDs)
	if len(checkIDs) == 0 {
		return fmt.Errorf("at least one check_id is required")
	}
	if len(agentIDs) == 0 {
		return fmt.Errorf("at least one agent_id is required")
	}
	if op != AssignmentOpAssign && op != AssignmentOpDetach {
		return fmt.Errorf("op must be assign or detach")
	}

	for _, aid := range agentIDs {
		if _, err := s.GetAgent(ctx, aid); err != nil {
			if errors.Is(err, ErrNotFound) {
				return fmt.Errorf("agent %d not found", aid)
			}
			return err
		}
	}
	for _, cid := range checkIDs {
		if _, err := s.GetCheck(ctx, cid); err != nil {
			if errors.Is(err, ErrNotFound) {
				return fmt.Errorf("check %d not found", cid)
			}
			return err
		}
	}

	if op == AssignmentOpDetach {
		byCheck, err := s.checkAgentIDsByCheckIDs(ctx, checkIDs)
		if err != nil {
			return err
		}
		removeSet := map[int64]struct{}{}
		for _, aid := range agentIDs {
			removeSet[aid] = struct{}{}
		}
		for _, cid := range checkIDs {
			remaining := 0
			for _, aid := range byCheck[cid] {
				if _, drop := removeSet[aid]; !drop {
					remaining++
				}
			}
			if remaining == 0 {
				return fmt.Errorf("cannot detach: check %d would have no agents", cid)
			}
		}
	}

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if op == AssignmentOpAssign {
		for _, cid := range checkIDs {
			for _, aid := range agentIDs {
				if _, err := tx.ExecContext(ctx, `
					INSERT OR IGNORE INTO check_assignments (check_id, agent_id) VALUES (?, ?)
				`, cid, aid); err != nil {
					return err
				}
			}
		}
	} else {
		for _, cid := range checkIDs {
			for _, aid := range agentIDs {
				if _, err := tx.ExecContext(ctx, `
					DELETE FROM check_assignments WHERE check_id = ? AND agent_id = ?
				`, cid, aid); err != nil {
					return err
				}
			}
		}
	}
	if err := bumpConfigVersionsTx(ctx, tx, agentIDs); err != nil {
		return err
	}
	return tx.Commit()
}

func bumpConfigVersionsTx(ctx context.Context, tx *db.Tx, agentIDs []int64) error {
	for _, aid := range uniqueIDs(agentIDs) {
		if _, err := tx.ExecContext(ctx, `UPDATE agents SET config_version = config_version + 1 WHERE id = ?`, aid); err != nil {
			return err
		}
	}
	return nil
}

func uniqueIDs(ids []int64) []int64 {
	seen := map[int64]struct{}{}
	var out []int64
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func (s *Store) validateReachabilityTarget(ctx context.Context, typ string, config json.RawMessage) error {
	if typ != models.CheckTypeAgentReachability {
		return nil
	}
	if len(config) == 0 {
		config = json.RawMessage(`{}`)
	}
	var cfg probes.AgentReachabilityConfig
	if err := json.Unmarshal(config, &cfg); err != nil {
		return fmt.Errorf("invalid agent_reachability config: %w", err)
	}
	target, err := s.GetAgent(ctx, cfg.TargetAgentID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return fmt.Errorf("target agent %d not found", cfg.TargetAgentID)
		}
		return err
	}
	if target.ProbeAddress == nil || strings.TrimSpace(*target.ProbeAddress) == "" {
		return fmt.Errorf("target agent %q has no probe_address configured", target.Name)
	}
	if _, err := probes.ParseProbeAddress(*target.ProbeAddress); err != nil {
		return fmt.Errorf("target probe_address: %w", err)
	}
	return nil
}

func validateCheckInput(name, typ string, config json.RawMessage, interval, timeout, retries, failThreshold int, agentIDs []int64) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("name is required")
	}
	switch typ {
	case models.CheckTypeHTTP, models.CheckTypeTCP, models.CheckTypeICMP,
		models.CheckTypeDNS, models.CheckTypeSSL, models.CheckTypeAgentReachability,
		models.CheckTypeHTTPChain:
	default:
		return fmt.Errorf("type must be http, tcp, icmp, dns, ssl, agent_reachability, or http_chain")
	}
	if len(config) > 0 && !json.Valid(config) {
		return fmt.Errorf("config_json must be valid json")
	}
	if err := validateCheckConfig(typ, config); err != nil {
		return err
	}
	if interval < 5 {
		return fmt.Errorf("interval_sec must be >= 5")
	}
	if timeout < 100 {
		return fmt.Errorf("timeout_ms must be >= 100")
	}
	if retries < 0 || retries > 10 {
		return fmt.Errorf("retries must be 0-10")
	}
	if failThreshold < 1 {
		return fmt.Errorf("fail_threshold must be >= 1")
	}
	if len(agentIDs) == 0 {
		return fmt.Errorf("at least one agent assignment is required")
	}
	return nil
}

func validateCheckConfig(typ string, config json.RawMessage) error {
	if len(config) == 0 {
		config = json.RawMessage(`{}`)
	}
	switch typ {
	case models.CheckTypeHTTP:
		var cfg probes.HTTPConfig
		if err := json.Unmarshal(config, &cfg); err != nil {
			return fmt.Errorf("invalid http config: %w", err)
		}
		if strings.TrimSpace(cfg.URL) == "" {
			return fmt.Errorf("url is required")
		}
	case models.CheckTypeTCP:
		var cfg probes.TCPConfig
		if err := json.Unmarshal(config, &cfg); err != nil {
			return fmt.Errorf("invalid tcp config: %w", err)
		}
		if strings.TrimSpace(cfg.Host) == "" {
			return fmt.Errorf("host is required")
		}
		if cfg.Port <= 0 || cfg.Port > 65535 {
			return fmt.Errorf("port must be 1-65535")
		}
	case models.CheckTypeICMP:
		var cfg probes.ICMPConfig
		if err := json.Unmarshal(config, &cfg); err != nil {
			return fmt.Errorf("invalid icmp config: %w", err)
		}
		if strings.TrimSpace(cfg.Host) == "" {
			return fmt.Errorf("host is required")
		}
	case models.CheckTypeDNS:
		var cfg probes.DNSConfig
		if err := json.Unmarshal(config, &cfg); err != nil {
			return fmt.Errorf("invalid dns config: %w", err)
		}
		if strings.TrimSpace(cfg.Name) == "" {
			return fmt.Errorf("name is required")
		}
	case models.CheckTypeSSL:
		var cfg probes.SSLConfig
		if err := json.Unmarshal(config, &cfg); err != nil {
			return fmt.Errorf("invalid ssl config: %w", err)
		}
		if strings.TrimSpace(cfg.Host) == "" {
			return fmt.Errorf("host is required")
		}
	case models.CheckTypeAgentReachability:
		var cfg probes.AgentReachabilityConfig
		if err := json.Unmarshal(config, &cfg); err != nil {
			return fmt.Errorf("invalid agent_reachability config: %w", err)
		}
		if cfg.TargetAgentID <= 0 {
			return fmt.Errorf("target_agent_id is required")
		}
		method := strings.ToLower(strings.TrimSpace(cfg.Method))
		if method == "" {
			method = "icmp"
		}
		switch method {
		case "icmp", "tcp", "http", "https":
		default:
			return fmt.Errorf("method must be icmp, tcp, or http")
		}
	case models.CheckTypeHTTPChain:
		var cfg probes.ChainConfig
		if err := json.Unmarshal(config, &cfg); err != nil {
			return fmt.Errorf("invalid http_chain config: %w", err)
		}
		if err := probes.ValidateChainConfig(&cfg); err != nil {
			return err
		}
	}
	return nil
}

// IsCheckAssignedToAgent reports whether the agent is assigned to the check.
func (s *Store) IsCheckAssignedToAgent(ctx context.Context, checkID, agentID int64) (bool, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `
		SELECT 1 FROM check_assignments WHERE check_id = ? AND agent_id = ? LIMIT 1
	`, checkID, agentID).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// ListAssignedChecksForAgent returns checks assigned to an agent.
func (s *Store) ListAssignedChecksForAgent(ctx context.Context, agentID int64) ([]models.Check, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT c.id, c.name, c.type, c.config_json, c.interval_sec, c.timeout_ms, c.retries, c.fail_threshold, c.incident_logging_enabled,
		       c.mute_until, c.state, c.team_id, c.created_at
		FROM checks c
		INNER JOIN check_assignments a ON a.check_id = c.id
		WHERE a.agent_id = ?
		ORDER BY c.id
	`, agentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Check
	for rows.Next() {
		c, err := scanCheck(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
