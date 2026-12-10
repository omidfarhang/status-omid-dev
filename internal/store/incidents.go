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

// ListIncidentsFilter filters the global incident list.
type ListIncidentsFilter struct {
	CheckID *int64
	AgentID *int64
	Status  string // open | resolved | empty=all
	Limit   int
	Offset  int
	// ApplyTeamACL restricts to incidents whose check is unowned (team_id NULL)
	// or owned by one of TeamIDs. Used for non-admin viewers.
	ApplyTeamACL bool
	TeamIDs      []int64
}

func (f ListIncidentsFilter) incidentsWhere(args []any) (string, []any) {
	q := ` WHERE 1=1`
	if f.CheckID != nil {
		q += ` AND i.check_id = ?`
		args = append(args, *f.CheckID)
	}
	if f.AgentID != nil {
		// Incidents involving this agent: assigned to the check, or reported a failure during the window.
		q += ` AND (
			EXISTS (
				SELECT 1 FROM check_assignments ca
				WHERE ca.check_id = i.check_id AND ca.agent_id = ?
			)
			OR EXISTS (
				SELECT 1 FROM results r
				WHERE r.check_id = i.check_id
				  AND r.agent_id = ?
				  AND r.ok = 0
				  AND r.checked_at >= i.opened_at
				  AND r.checked_at <= COALESCE(i.resolved_at, r.checked_at)
			)
		)`
		args = append(args, *f.AgentID, *f.AgentID)
	}
	if f.Status != "" {
		q += ` AND i.status = ?`
		args = append(args, f.Status)
	}
	if f.ApplyTeamACL {
		// Require a live check row so deleted-check orphans are not treated as unowned.
		q += ` AND c.id IS NOT NULL AND (c.team_id IS NULL`
		if len(f.TeamIDs) > 0 {
			placeholders := make([]string, len(f.TeamIDs))
			for i, id := range f.TeamIDs {
				placeholders[i] = "?"
				args = append(args, id)
			}
			q += ` OR c.team_id IN (` + strings.Join(placeholders, ",") + `)`
		}
		q += `)`
	}
	return q, args
}

// ListIncidents returns incidents matching the filter (newest first) and total count.
func (s *Store) ListIncidents(ctx context.Context, f ListIncidentsFilter) ([]models.Incident, int, error) {
	f.Limit, f.Offset = NormalizePage(f.Limit, f.Offset)

	from := `
		FROM incidents i
		LEFT JOIN checks c ON c.id = i.check_id
	`
	countArgs := []any{}
	where, countArgs := f.incidentsWhere(countArgs)
	var total int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) `+from+where, countArgs...).Scan(&total); err != nil {
		return nil, 0, err
	}

	listArgs := []any{}
	where, listArgs = f.incidentsWhere(listArgs)
	q := `
		SELECT i.id, i.check_id, c.name, i.status, i.opened_at, i.resolved_at, i.summary, i.severity, i.peak_severity
		` + from + where + ` ORDER BY i.opened_at DESC`
	q, listArgs = appendLimitOffset(q, listArgs, f.Limit, f.Offset)

	rows, err := s.DB.QueryContext(ctx, q, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	incs, err := scanIncidents(rows)
	if err != nil {
		return nil, 0, err
	}
	if incs == nil {
		incs = []models.Incident{}
	}
	now := time.Now().UTC()
	agentsByInc, err := s.confirmingAgentsByIncidents(ctx, incs, now)
	if err != nil {
		return nil, 0, err
	}
	for i := range incs {
		enrichIncident(&incs[i], now)
		agents := agentsByInc[incs[i].ID]
		if agents == nil {
			agents = []string{}
		}
		incs[i].ConfirmingAgents = agents
	}
	return incs, total, nil
}

// GetIncidentDetail returns an incident with updates and confirming agents.
func (s *Store) GetIncidentDetail(ctx context.Context, id int64) (*models.IncidentDetail, error) {
	inc, err := s.GetIncident(ctx, id)
	if err != nil {
		return nil, err
	}
	enrichIncident(inc, time.Now().UTC())
	agents, err := s.confirmingAgents(ctx, *inc)
	if err != nil {
		return nil, err
	}
	inc.ConfirmingAgents = agents

	updates, err := s.ListIncidentUpdates(ctx, id)
	if err != nil {
		return nil, err
	}
	if updates == nil {
		updates = []models.IncidentUpdate{}
	}
	return &models.IncidentDetail{Incident: *inc, Updates: updates}, nil
}

// ListIncidentUpdates returns timeline rows for an incident.
func (s *Store) ListIncidentUpdates(ctx context.Context, incidentID int64) ([]models.IncidentUpdate, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT id, incident_id, status, message, created_at, severity
		FROM incident_updates
		WHERE incident_id = ?
		ORDER BY created_at ASC, id ASC
	`, incidentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.IncidentUpdate
	for rows.Next() {
		var u models.IncidentUpdate
		var msg, severity sql.NullString
		var created string
		if err := rows.Scan(&u.ID, &u.IncidentID, &u.Status, &msg, &created, &severity); err != nil {
			return nil, err
		}
		if msg.Valid {
			u.Message = msg.String
		}
		t, err := parseTime(created)
		if err != nil {
			return nil, err
		}
		u.CreatedAt = t
		u.Severity = severity.String
		out = append(out, u)
	}
	return out, rows.Err()
}

func enrichIncident(inc *models.Incident, now time.Time) {
	end := now
	if inc.ResolvedAt != nil {
		end = *inc.ResolvedAt
	}
	if !inc.OpenedAt.IsZero() {
		inc.DurationSec = int64(end.Sub(inc.OpenedAt).Seconds())
		if inc.DurationSec < 0 {
			inc.DurationSec = 0
		}
	}
}

func (s *Store) confirmingAgents(ctx context.Context, inc models.Incident) ([]string, error) {
	byInc, err := s.confirmingAgentsByIncidents(ctx, []models.Incident{inc}, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	names := byInc[inc.ID]
	if names == nil {
		names = []string{}
	}
	return names, nil
}

// confirmingAgentsByIncidents loads failure-reporting agent names for many incidents in one query.
func (s *Store) confirmingAgentsByIncidents(ctx context.Context, incs []models.Incident, now time.Time) (map[int64][]string, error) {
	out := make(map[int64][]string, len(incs))
	for _, inc := range incs {
		out[inc.ID] = []string{}
	}
	if len(incs) == 0 {
		return out, nil
	}

	placeholders := make([]string, len(incs))
	args := make([]any, 0, len(incs)+1)
	args = append(args, formatTime(now.UTC()))
	for i, inc := range incs {
		placeholders[i] = "?"
		args = append(args, inc.ID)
	}

	rows, err := s.DB.QueryContext(ctx, fmt.Sprintf(`
		SELECT DISTINCT i.id, a.name
		FROM incidents i
		INNER JOIN results r ON r.check_id = i.check_id
		  AND r.ok = 0
		  AND r.checked_at >= i.opened_at
		  AND r.checked_at <= COALESCE(i.resolved_at, ?)
		INNER JOIN agents a ON a.id = r.agent_id
		WHERE i.id IN (%s)
		ORDER BY i.id, a.name
	`, strings.Join(placeholders, ",")), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var incidentID int64
		var name string
		if err := rows.Scan(&incidentID, &name); err != nil {
			return nil, err
		}
		out[incidentID] = append(out[incidentID], name)
	}
	return out, rows.Err()
}

// EnrichIncidents fills duration (and optionally confirming agents) for a slice.
func EnrichIncidents(incs []models.Incident, now time.Time) {
	for i := range incs {
		enrichIncident(&incs[i], now)
	}
}

// GetOpenIncidentID returns the open incident id for a check, or 0.
func (s *Store) GetOpenIncidentID(ctx context.Context, checkID int64) (int64, error) {
	var id int64
	err := s.DB.QueryRowContext(ctx, `
		SELECT id FROM incidents WHERE check_id = ? AND status = ? LIMIT 1
	`, checkID, models.IncidentOpen).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

type CheckEvaluation struct {
	State    string
	Severity string
	Summary  string
	Recover  bool
	At       time.Time
}

// ApplyCheckEvaluation saves state and incident history together. The check row
// serializes incident writers for the same check across main replicas.
func (s *Store) ApplyCheckEvaluation(ctx context.Context, checkID int64, evaluation CheckEvaluation) (incidentID int64, opened bool, err error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, false, err
	}
	defer tx.Rollback()

	var enabled bool
	err = tx.QueryRowContext(ctx, `
		UPDATE checks SET state = ? WHERE id = ? RETURNING incident_logging_enabled
	`, evaluation.State, checkID).Scan(&enabled)
	if err != nil {
		return 0, false, err
	}
	if evaluation.Severity == "" && !evaluation.Recover {
		return 0, false, tx.Commit()
	}

	var previous, openedAt string
	err = tx.QueryRowContext(ctx, `
		SELECT id, severity, opened_at FROM incidents WHERE check_id = ? AND status = ?
		ORDER BY id DESC LIMIT 1
	`, checkID, models.IncidentOpen).Scan(&incidentID, &previous, &openedAt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, false, err
	}

	var updateStatus, message string
	var updateSeverity any
	switch {
	case incidentID == 0 && enabled && evaluation.Severity != "":
		incidentID, err = tx.ExecInsertID(ctx, `
			INSERT INTO incidents (check_id, status, opened_at, summary, severity, peak_severity)
			VALUES (?, ?, ?, ?, ?, ?)
		`, checkID, models.IncidentOpen, formatTime(evaluation.At), evaluation.Summary, evaluation.Severity, evaluation.Severity)
		opened = true
		updateStatus, message, updateSeverity = models.IncidentUpdateInvestigating, evaluation.Summary, evaluation.Severity
	case incidentID != 0 && evaluation.Recover:
		start, parseErr := parseTime(openedAt)
		if parseErr != nil {
			return 0, false, parseErr
		}
		resolvedAt := evaluation.At
		if resolvedAt.Before(start) {
			resolvedAt = start
		}
		_, err = tx.ExecContext(ctx, `UPDATE incidents SET status = ?, resolved_at = ? WHERE id = ?`,
			models.IncidentResolved, formatTime(resolvedAt), incidentID)
		updateStatus = models.IncidentUpdateResolved
	case incidentID != 0 && evaluation.Severity != "" && evaluation.Severity != previous:
		_, err = tx.ExecContext(ctx, `
			UPDATE incidents SET severity = ?, peak_severity = CASE WHEN ? = 'major' THEN 'major' ELSE peak_severity END
			WHERE id = ?
		`, evaluation.Severity, evaluation.Severity, incidentID)
		updateStatus, updateSeverity = models.IncidentUpdateMonitoring, evaluation.Severity
	default:
		err = nil
	}
	if err != nil {
		return 0, false, err
	}
	if updateStatus != "" {
		_, err = tx.ExecContext(ctx, `
			INSERT INTO incident_updates (incident_id, status, message, severity) VALUES (?, ?, ?, ?)
		`, incidentID, updateStatus, message, updateSeverity)
		if err != nil {
			return 0, false, err
		}
	}
	return incidentID, opened, tx.Commit()
}

// CreateIncidentUpdate appends a timeline row. Allowed statuses: investigating, monitoring, resolved.
func (s *Store) CreateIncidentUpdate(ctx context.Context, incidentID int64, status, message string) (*models.IncidentUpdate, error) {
	status = strings.ToLower(strings.TrimSpace(status))
	switch status {
	case models.IncidentUpdateInvestigating, models.IncidentUpdateMonitoring, models.IncidentUpdateResolved:
	default:
		return nil, fmt.Errorf("invalid update status %q", status)
	}
	message = strings.TrimSpace(message)

	if _, err := s.GetIncident(ctx, incidentID); err != nil {
		return nil, err
	}

	id, err := s.DB.ExecInsertID(ctx, `
		INSERT INTO incident_updates (incident_id, status, message)
		VALUES (?, ?, ?)
	`, incidentID, status, message)
	if err != nil {
		return nil, err
	}

	updates, err := s.ListIncidentUpdates(ctx, incidentID)
	if err != nil {
		return nil, err
	}
	for i := range updates {
		if updates[i].ID == id {
			return &updates[i], nil
		}
	}
	return &models.IncidentUpdate{
		ID:         id,
		IncidentID: incidentID,
		Status:     status,
		Message:    message,
		CreatedAt:  time.Now().UTC(),
	}, nil
}

// EnsureMonitoringUpdate inserts a one-time "monitoring" timeline row for an open incident
// after the initial investigating update (sustained DOWN).
func (s *Store) EnsureMonitoringUpdate(ctx context.Context, checkID int64, message string) error {
	incidentID, err := s.GetOpenIncidentID(ctx, checkID)
	if err != nil || incidentID == 0 {
		return err
	}

	var lastStatus string
	err = s.DB.QueryRowContext(ctx, `
		SELECT status FROM incident_updates
		WHERE incident_id = ?
		ORDER BY created_at DESC, id DESC
		LIMIT 1
	`, incidentID).Scan(&lastStatus)
	if errors.Is(err, sql.ErrNoRows) {
		lastStatus = ""
	} else if err != nil {
		return err
	}
	if lastStatus == models.IncidentUpdateMonitoring || lastStatus == models.IncidentUpdateResolved {
		return nil
	}
	if message == "" {
		message = "Still failing; monitoring"
	}
	_, err = s.CreateIncidentUpdate(ctx, incidentID, models.IncidentUpdateMonitoring, message)
	return err
}
