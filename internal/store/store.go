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

// Store wraps the main SQLite database.
type Store struct {
	DB *sql.DB
}

var ErrNotFound = errors.New("not found")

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

// ListAgents returns all agents.
func (s *Store) ListAgents(ctx context.Context) ([]models.Agent, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT id, name, slug, labels_json, version, last_seen, online, probe_address, config_version, created_at
		FROM agents ORDER BY CASE WHEN slug = 'local' THEN 0 ELSE 1 END, name
	`)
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

type scannable interface {
	Scan(dest ...any) error
}

func scanAgent(row scannable) (models.Agent, error) {
	var a models.Agent
	var slug, version, lastSeen, probe sql.NullString
	var online int
	var created string
	if err := row.Scan(&a.ID, &a.Name, &slug, &a.LabelsJSON, &version, &lastSeen, &online, &probe, &a.ConfigVersion, &created); err != nil {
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

// GetAgent returns one agent by id.
func (s *Store) GetAgent(ctx context.Context, id int64) (*models.Agent, error) {
	row := s.DB.QueryRowContext(ctx, `
		SELECT id, name, slug, labels_json, version, last_seen, online, probe_address, config_version, created_at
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

func (s *Store) agentAssignedCheckIDs(ctx context.Context, agentID int64) ([]int64, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT check_id FROM check_assignments WHERE agent_id = ? ORDER BY check_id`, agentID)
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
	return ids, rows.Err()
}

// ListChecks returns all checks with agent ids.
func (s *Store) ListChecks(ctx context.Context) ([]models.Check, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT id, name, type, config_json, interval_sec, timeout_ms, retries, fail_threshold,
		       mute_until, state, created_at
		FROM checks ORDER BY name
	`)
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
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		ids, err := s.checkAgentIDs(ctx, out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].AgentIDs = ids
	}
	return out, nil
}

func scanCheck(row scannable) (models.Check, error) {
	var c models.Check
	var mute sql.NullString
	var created string
	if err := row.Scan(
		&c.ID, &c.Name, &c.Type, &c.ConfigJSON, &c.IntervalSec, &c.TimeoutMs, &c.Retries, &c.FailThreshold,
		&mute, &c.State, &created,
	); err != nil {
		return c, err
	}
	t, err := nullTime(mute)
	if err != nil {
		return c, err
	}
	c.MuteUntil = t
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
	rows, err := s.DB.QueryContext(ctx, `SELECT agent_id FROM check_assignments WHERE check_id = ? ORDER BY agent_id`, checkID)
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
	return ids, rows.Err()
}

// GetCheck returns a check by id.
func (s *Store) GetCheck(ctx context.Context, id int64) (*models.Check, error) {
	row := s.DB.QueryRowContext(ctx, `
		SELECT id, name, type, config_json, interval_sec, timeout_ms, retries, fail_threshold,
		       mute_until, state, created_at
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
	Name          string
	Type          string
	Config        json.RawMessage
	IntervalSec   int
	TimeoutMs     int
	Retries       int
	FailThreshold int
	AgentIDs      []int64
}

// CreateCheck inserts a check and assignments.
func (s *Store) CreateCheck(ctx context.Context, in CreateCheckInput) (*models.Check, error) {
	if err := validateCheckInput(in.Name, in.Type, in.Config, in.IntervalSec, in.TimeoutMs, in.Retries, in.FailThreshold, in.AgentIDs); err != nil {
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

	res, err := tx.ExecContext(ctx, `
		INSERT INTO checks (name, type, config_json, interval_sec, timeout_ms, retries, fail_threshold, state)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, in.Name, in.Type, cfg, in.IntervalSec, in.TimeoutMs, in.Retries, in.FailThreshold, models.StateUnknown)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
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
	Name          string
	Type          string
	Config        json.RawMessage
	IntervalSec   int
	TimeoutMs     int
	Retries       int
	FailThreshold int
	AgentIDs      []int64
}

// UpdateCheck replaces check fields and assignments.
func (s *Store) UpdateCheck(ctx context.Context, id int64, in UpdateCheckInput) (*models.Check, error) {
	if err := validateCheckInput(in.Name, in.Type, in.Config, in.IntervalSec, in.TimeoutMs, in.Retries, in.FailThreshold, in.AgentIDs); err != nil {
		return nil, err
	}
	cfg := string(in.Config)
	if cfg == "" {
		cfg = "{}"
	}

	prevIDs, err := s.checkAgentIDs(ctx, id)
	if err != nil {
		return nil, err
	}

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx, `
		UPDATE checks SET name = ?, type = ?, config_json = ?, interval_sec = ?, timeout_ms = ?,
		                 retries = ?, fail_threshold = ?
		WHERE id = ?
	`, in.Name, in.Type, cfg, in.IntervalSec, in.TimeoutMs, in.Retries, in.FailThreshold, id)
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

func setAssignmentsTx(ctx context.Context, tx *sql.Tx, checkID int64, agentIDs []int64) error {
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

func bumpConfigVersionsTx(ctx context.Context, tx *sql.Tx, agentIDs []int64) error {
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

func validateCheckInput(name, typ string, config json.RawMessage, interval, timeout, retries, failThreshold int, agentIDs []int64) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("name is required")
	}
	switch typ {
	case models.CheckTypeHTTP, models.CheckTypeTCP:
	default:
		return fmt.Errorf("type must be http or tcp")
	}
	if len(config) > 0 && !json.Valid(config) {
		return fmt.Errorf("config_json must be valid json")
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

// ListAssignedChecksForAgent returns checks assigned to an agent.
func (s *Store) ListAssignedChecksForAgent(ctx context.Context, agentID int64) ([]models.Check, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT c.id, c.name, c.type, c.config_json, c.interval_sec, c.timeout_ms, c.retries, c.fail_threshold,
		       c.mute_until, c.state, c.created_at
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
