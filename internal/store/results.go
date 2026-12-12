package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
)

// InsertResultInput is a probe result to persist.
type InsertResultInput struct {
	ID        string
	CheckID   int64
	AgentID   int64
	OK        bool
	LatencyMs int
	Message   string
	CheckedAt time.Time
}

// InsertResult inserts a result idempotently by UUID. Returns inserted=false if duplicate.
func (s *Store) InsertResult(ctx context.Context, in InsertResultInput) (inserted bool, err error) {
	ok := 0
	if in.OK {
		ok = 1
	}
	var latency any
	if in.LatencyMs > 0 || in.OK {
		latency = in.LatencyMs
	}
	res, err := s.DB.ExecContext(ctx, `
		INSERT OR IGNORE INTO results (id, check_id, agent_id, ok, latency_ms, message, checked_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, in.ID, in.CheckID, in.AgentID, ok, latency, in.Message, formatTime(in.CheckedAt))
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// ListResultsForCheck returns recent results for a check.
func (s *Store) ListResultsForCheck(ctx context.Context, checkID int64, limit int) ([]models.Result, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.DB.QueryContext(ctx, `
		SELECT r.id, r.check_id, r.agent_id, a.name, r.ok, r.latency_ms, r.message, r.checked_at, r.created_at
		FROM results r
		LEFT JOIN agents a ON a.id = r.agent_id
		WHERE r.check_id = ?
		ORDER BY r.checked_at DESC
		LIMIT ?
	`, checkID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.Result
	for rows.Next() {
		r, err := scanResult(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func scanResult(row scannable) (models.Result, error) {
	var r models.Result
	var okInt int
	var latency sql.NullInt64
	var msg, agentName sql.NullString
	var checked, created string
	if err := row.Scan(&r.ID, &r.CheckID, &r.AgentID, &agentName, &okInt, &latency, &msg, &checked, &created); err != nil {
		return r, err
	}
	r.OK = okInt == 1
	if agentName.Valid {
		r.AgentName = agentName.String
	}
	if latency.Valid {
		v := int(latency.Int64)
		r.LatencyMs = &v
	}
	if msg.Valid {
		r.Message = msg.String
	}
	ct, err := parseTime(checked)
	if err != nil {
		return r, err
	}
	r.CheckedAt = ct
	crt, err := parseTime(created)
	if err != nil {
		return r, err
	}
	r.CreatedAt = crt
	return r, nil
}

// UpsertRuntime updates consecutive counters and last outcome for (check, agent).
func (s *Store) UpsertRuntime(ctx context.Context, checkID, agentID int64, ok bool, latencyMs int, message string, checkedAt time.Time, failThreshold int) (failures, successes int, err error) {
	var prevFail, prevSucc int
	err = s.DB.QueryRowContext(ctx, `
		SELECT consecutive_failures, consecutive_successes FROM check_runtime
		WHERE check_id = ? AND agent_id = ?
	`, checkID, agentID).Scan(&prevFail, &prevSucc)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, 0, err
	}
	if ok {
		successes = prevSucc + 1
		failures = 0
	} else {
		failures = prevFail + 1
		successes = 0
	}
	_ = failThreshold // callers use returned counters

	okInt := 0
	if ok {
		okInt = 1
	}
	_, err = s.DB.ExecContext(ctx, `
		INSERT INTO check_runtime (
			check_id, agent_id, consecutive_failures, consecutive_successes,
			last_ok, last_latency_ms, last_message, last_checked_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(check_id, agent_id) DO UPDATE SET
			consecutive_failures = excluded.consecutive_failures,
			consecutive_successes = excluded.consecutive_successes,
			last_ok = excluded.last_ok,
			last_latency_ms = excluded.last_latency_ms,
			last_message = excluded.last_message,
			last_checked_at = excluded.last_checked_at
	`, checkID, agentID, failures, successes, okInt, latencyMs, message, formatTime(checkedAt))
	return failures, successes, err
}

// ListRuntimesForCheck returns per-agent runtime rows.
func (s *Store) ListRuntimesForCheck(ctx context.Context, checkID int64) ([]models.CheckRuntime, error) {
	byCheck, err := s.listRuntimesForChecks(ctx, []int64{checkID})
	if err != nil {
		return nil, err
	}
	out := byCheck[checkID]
	if out == nil {
		out = []models.CheckRuntime{}
	}
	return out, nil
}

// listRuntimesForChecks loads per-agent runtime rows for many checks in one query.
func (s *Store) listRuntimesForChecks(ctx context.Context, checkIDs []int64) (map[int64][]models.CheckRuntime, error) {
	out := make(map[int64][]models.CheckRuntime, len(checkIDs))
	for _, id := range checkIDs {
		out[id] = []models.CheckRuntime{}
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
		SELECT r.check_id, r.agent_id, a.name, r.consecutive_failures, r.consecutive_successes,
		       r.last_ok, r.last_latency_ms, r.last_message, r.last_checked_at
		FROM check_runtime r
		LEFT JOIN agents a ON a.id = r.agent_id
		WHERE r.check_id IN (%s)
		ORDER BY r.check_id, a.name
	`, strings.Join(placeholders, ",")), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var rt models.CheckRuntime
		var lastOK sql.NullInt64
		var latency sql.NullInt64
		var msg, checked, agentName sql.NullString
		if err := rows.Scan(
			&rt.CheckID, &rt.AgentID, &agentName, &rt.ConsecutiveFailures, &rt.ConsecutiveSuccesses,
			&lastOK, &latency, &msg, &checked,
		); err != nil {
			return nil, err
		}
		if agentName.Valid {
			rt.AgentName = agentName.String
		}
		if lastOK.Valid {
			v := lastOK.Int64 == 1
			rt.LastOK = &v
		}
		if latency.Valid {
			v := int(latency.Int64)
			rt.LastLatencyMs = &v
		}
		if msg.Valid {
			rt.LastMessage = &msg.String
		}
		t, err := nullTime(checked)
		if err != nil {
			return nil, err
		}
		rt.LastCheckedAt = t
		out[rt.CheckID] = append(out[rt.CheckID], rt)
	}
	return out, rows.Err()
}

// SetCheckState updates rolled-up check state.
func (s *Store) SetCheckState(ctx context.Context, checkID int64, state string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE checks SET state = ? WHERE id = ?`, state, checkID)
	return err
}

// AssignmentAgentState is one assignee's online + streak + last message for rollup.
type AssignmentAgentState struct {
	AgentID     int64
	Online      bool
	Fail        int
	Succ        int
	LastMessage string
}

// AssignmentAgentStates returns online flags for assignees.
func (s *Store) AssignmentAgentStates(ctx context.Context, checkID int64) ([]AssignmentAgentState, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT a.id, a.online,
		       COALESCE(r.consecutive_failures, 0),
		       COALESCE(r.consecutive_successes, 0),
		       COALESCE(r.last_message, '')
		FROM check_assignments ca
		INNER JOIN agents a ON a.id = ca.agent_id
		LEFT JOIN check_runtime r ON r.check_id = ca.check_id AND r.agent_id = ca.agent_id
		WHERE ca.check_id = ?
	`, checkID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []AssignmentAgentState
	for rows.Next() {
		var id int64
		var online, fail, succ int
		var msg string
		if err := rows.Scan(&id, &online, &fail, &succ, &msg); err != nil {
			return nil, err
		}
		out = append(out, AssignmentAgentState{
			AgentID: id, Online: online == 1, Fail: fail, Succ: succ, LastMessage: msg,
		})
	}
	return out, rows.Err()
}

// OpenIncident creates an open incident if none exists.
func (s *Store) OpenIncident(ctx context.Context, checkID int64, summary string, at time.Time) (*models.Incident, error) {
	var existing int64
	err := s.DB.QueryRowContext(ctx, `
		SELECT id FROM incidents WHERE check_id = ? AND status = ? LIMIT 1
	`, checkID, models.IncidentOpen).Scan(&existing)
	if err == nil {
		return s.GetIncident(ctx, existing)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	id, err := s.DB.ExecInsertID(ctx, `
		INSERT INTO incidents (check_id, status, opened_at, summary)
		VALUES (?, ?, ?, ?)
	`, checkID, models.IncidentOpen, formatTime(at), summary)
	if err != nil {
		return nil, err
	}
	_, _ = s.DB.ExecContext(ctx, `
		INSERT INTO incident_updates (incident_id, status, message, automatic)
		VALUES (?, ?, ?, TRUE)
	`, id, models.IncidentUpdateInvestigating, summary)
	return s.GetIncident(ctx, id)
}

// ResolveOpenIncident resolves the open incident for a check.
func (s *Store) ResolveOpenIncident(ctx context.Context, checkID int64, at time.Time) (*models.Incident, error) {
	var id int64
	err := s.DB.QueryRowContext(ctx, `
		SELECT id FROM incidents WHERE check_id = ? AND status = ? LIMIT 1
	`, checkID, models.IncidentOpen).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	_, err = s.DB.ExecContext(ctx, `
		UPDATE incidents SET status = ?, resolved_at = ? WHERE id = ?
	`, models.IncidentResolved, formatTime(at), id)
	if err != nil {
		return nil, err
	}
	_, _ = s.DB.ExecContext(ctx, `
		INSERT INTO incident_updates (incident_id, status, message, automatic)
		VALUES (?, ?, 'Check recovered', TRUE)
	`, id, models.IncidentUpdateResolved)
	return s.GetIncident(ctx, id)
}

// GetIncident returns an incident by id.
func (s *Store) GetIncident(ctx context.Context, id int64) (*models.Incident, error) {
	var inc models.Incident
	var opened, resolved sql.NullString
	var summary sql.NullString
	var checkName sql.NullString
	err := s.DB.QueryRowContext(ctx, `
		SELECT i.id, i.check_id, c.name, i.status, i.opened_at, i.resolved_at, i.summary, i.severity, i.peak_severity, i.description
		FROM incidents i
		LEFT JOIN checks c ON c.id = i.check_id
		WHERE i.id = ?
	`, id).Scan(&inc.ID, &inc.CheckID, &checkName, &inc.Status, &opened, &resolved, &summary, &inc.Severity, &inc.PeakSeverity, &inc.Description)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if checkName.Valid {
		inc.CheckName = checkName.String
	}
	ot, err := parseTime(opened.String)
	if err != nil {
		return nil, err
	}
	inc.OpenedAt = ot
	rt, err := nullTime(resolved)
	if err != nil {
		return nil, err
	}
	inc.ResolvedAt = rt
	if summary.Valid {
		inc.Summary = summary.String
	}
	return &inc, nil
}

// ListIncidentsForCheck returns recent incidents for a check.
func (s *Store) ListIncidentsForCheck(ctx context.Context, checkID int64, limit int) ([]models.Incident, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.DB.QueryContext(ctx, `
		SELECT i.id, i.check_id, c.name, i.status, i.opened_at, i.resolved_at, i.summary, i.severity, i.peak_severity, i.description
		FROM incidents i
		LEFT JOIN checks c ON c.id = i.check_id
		WHERE i.check_id = ?
		ORDER BY i.opened_at DESC
		LIMIT ?
	`, checkID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanIncidents(rows)
}

// ListRecentIncidents returns global recent incidents.
func (s *Store) ListRecentIncidents(ctx context.Context, limit int) ([]models.Incident, error) {
	if limit <= 0 {
		limit = 10
	}
	rows, err := s.DB.QueryContext(ctx, `
		SELECT i.id, i.check_id, c.name, i.status, i.opened_at, i.resolved_at, i.summary, i.severity, i.peak_severity, i.description
		FROM incidents i
		LEFT JOIN checks c ON c.id = i.check_id
		ORDER BY i.opened_at DESC
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanIncidents(rows)
}

func scanIncidents(rows *sql.Rows) ([]models.Incident, error) {
	var out []models.Incident
	for rows.Next() {
		var inc models.Incident
		var opened, resolved, summary, checkName sql.NullString
		if err := rows.Scan(&inc.ID, &inc.CheckID, &checkName, &inc.Status, &opened, &resolved, &summary, &inc.Severity, &inc.PeakSeverity, &inc.Description); err != nil {
			return nil, err
		}
		if checkName.Valid {
			inc.CheckName = checkName.String
		}
		ot, err := parseTime(opened.String)
		if err != nil {
			return nil, err
		}
		inc.OpenedAt = ot
		rt, err := nullTime(resolved)
		if err != nil {
			return nil, err
		}
		inc.ResolvedAt = rt
		if summary.Valid {
			inc.Summary = summary.String
		}
		out = append(out, inc)
	}
	return out, rows.Err()
}

// Overview builds admin overview counts.
func (s *Store) Overview(ctx context.Context) (*models.Overview, error) {
	ov := &models.Overview{}
	_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM checks WHERE state = ?`, models.StateUp).Scan(&ov.ChecksUp)
	_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM checks WHERE state = ?`, models.StateDown).Scan(&ov.ChecksDown)
	_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM checks WHERE state = ?`, models.StateWarn).Scan(&ov.ChecksWarn)
	_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM checks WHERE state = ?`, models.StateUnknown).Scan(&ov.ChecksUnknown)
	_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM checks WHERE state = ?`, models.StateMaintenance).Scan(&ov.ChecksMaintenance)
	_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM agents WHERE online = 1`).Scan(&ov.AgentsOnline)
	_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM agents WHERE online = 0`).Scan(&ov.AgentsOffline)

	rows, err := s.DB.QueryContext(ctx, `
		SELECT id, name, type, config_json, interval_sec, timeout_ms, retries, fail_threshold, incident_logging_enabled,
		       mute_until, state, team_id, created_at
		FROM checks
		WHERE state IN (?, ?, ?)
		ORDER BY CASE state WHEN 'down' THEN 0 WHEN 'warn' THEN 1 ELSE 2 END, name
		LIMIT 5
	`, models.StateDown, models.StateWarn, models.StateUnknown)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		c, err := scanCheck(rows)
		if err != nil {
			return nil, err
		}
		ov.TopProblems = append(ov.TopProblems, c)
	}
	if ov.TopProblems == nil {
		ov.TopProblems = []models.Check{}
	}

	incs, err := s.ListRecentIncidents(ctx, 5)
	if err != nil {
		return nil, err
	}
	if incs == nil {
		incs = []models.Incident{}
	}
	EnrichIncidents(incs, time.Now().UTC())
	ov.RecentIncidents = incs
	return ov, nil
}

// GetCheckDetail assembles check detail payload.
// Window / From+To select history/latency range (1h|6h|24h|1d|7d|30d|90d|1y|custom).
func (s *Store) GetCheckDetail(ctx context.Context, id int64, opts CheckStatsOpts) (*models.CheckDetail, error) {
	c, err := s.GetCheck(ctx, id)
	if err != nil {
		return nil, err
	}
	runtimes, err := s.ListRuntimesForCheck(ctx, id)
	if err != nil {
		return nil, err
	}
	if runtimes == nil {
		runtimes = []models.CheckRuntime{}
	}
	results, err := s.ListResultsForCheck(ctx, id, 50)
	if err != nil {
		return nil, err
	}
	if results == nil {
		results = []models.Result{}
	}
	incs, err := s.ListIncidentsForCheck(ctx, id, 20)
	if err != nil {
		return nil, err
	}
	if incs == nil {
		incs = []models.Incident{}
	}
	EnrichIncidents(incs, time.Now().UTC())
	detail := &models.CheckDetail{
		Check:     *c,
		Runtimes:  runtimes,
		Results:   results,
		Incidents: incs,
	}
	if err := s.attachCheckStats(ctx, detail, opts); err != nil {
		return nil, err
	}
	return detail, nil
}
