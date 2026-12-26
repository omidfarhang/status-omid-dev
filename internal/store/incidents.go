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

// ListIncidentsFilter filters the global incident list.
type ListIncidentsFilter struct {
	OpenedFrom, OpenedBefore time.Time
	CheckID                  *int64
	AgentID                  *int64
	AgentMatch               string
	Severity                 string
	LatestUpdate             bool
	Status                   string // open | resolved | empty=all
	Limit                    int
	Offset                   int
	OpenFirst                bool
	// ApplyTeamACL restricts to incidents whose check is unowned (team_id NULL)
	// or owned by one of TeamIDs. Used for non-admin viewers.
	ApplyTeamACL bool
	TeamIDs      []int64
}

func (f ListIncidentsFilter) incidentsWhere(args []any) (string, []any) {
	q := ` WHERE 1=1`
	if !f.OpenedFrom.IsZero() {
		q += " AND i.opened_at >= ?"
		args = append(args, incidentTimeBoundary(f.OpenedFrom))
	}
	if !f.OpenedBefore.IsZero() {
		q += " AND i.opened_at < ?"
		args = append(args, incidentTimeBoundary(f.OpenedBefore))
	}
	if f.CheckID != nil {
		q += ` AND i.check_id = ?`
		args = append(args, *f.CheckID)
	}
	if f.AgentID != nil {
		assigned := `EXISTS (
				SELECT 1 FROM check_assignments ca
				WHERE ca.check_id = i.check_id AND ca.agent_id = ?
			)`
		reported := `EXISTS (
				SELECT 1 FROM results r
				WHERE r.check_id = i.check_id
				  AND r.agent_id = ?
				  AND r.ok = 0
				  AND r.checked_at >= i.opened_at
				  AND r.checked_at <= COALESCE(i.resolved_at, ?)
			)`
		switch f.AgentMatch {
		case "assigned":
			q += " AND " + assigned
			args = append(args, *f.AgentID)
		case "reported":
			q += " AND " + reported
			args = append(args, *f.AgentID, formatTime(time.Now()))
		default:
			q += " AND (" + assigned + " OR " + reported + ")"
			args = append(args, *f.AgentID, *f.AgentID, formatTime(time.Now()))
		}
	}
	if f.Severity != "" {
		q += " AND (CASE WHEN i.status = 'resolved' THEN i.peak_severity ELSE i.severity END) = ?"
		args = append(args, f.Severity)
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

func incidentTimeBoundary(value time.Time) string {
	if value.Nanosecond() == 0 {
		return strings.TrimSuffix(formatTime(value), "Z")
	}
	return formatTime(value)
}

// ListIncidents returns matching incidents and total count, newest first within each group.
func (s *Store) ListIncidents(ctx context.Context, f ListIncidentsFilter) ([]models.Incident, int, error) {
	f.Limit, f.Offset = NormalizePage(f.Limit, f.Offset)

	from := `
		FROM incidents i
		LEFT JOIN checks c ON c.id = i.check_id
	`
	where, countArgs := f.incidentsWhere(nil)
	var total int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) `+from+where, countArgs...).Scan(&total); err != nil {
		return nil, 0, err
	}

	listArgs := countArgs
	order := "i.opened_at DESC, i.id DESC"
	if f.OpenFirst {
		order = "CASE WHEN i.status = 'resolved' THEN 1 ELSE 0 END, i.opened_at DESC, i.id DESC"
	}
	q := `
		SELECT ` + incidentColumns + `
		` + from + where + ` ORDER BY ` + order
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
	if f.LatestUpdate && len(incs) > 0 {
		if err := s.loadLatestUpdates(ctx, incs); err != nil {
			return nil, 0, err
		}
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

func (s *Store) loadLatestUpdates(ctx context.Context, incidents []models.Incident) error {
	ids := make([]any, len(incidents))
	byID := make(map[int64]*models.Incident, len(incidents))
	for index := range incidents {
		ids[index] = incidents[index].ID
		byID[incidents[index].ID] = &incidents[index]
	}
	rows, err := s.DB.QueryContext(ctx, `
		SELECT `+incidentUpdateColumns+` FROM incident_updates u
		WHERE u.incident_id IN (`+strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")+`)
		AND u.id = (SELECT latest.id FROM incident_updates latest
			WHERE latest.incident_id = u.incident_id
			ORDER BY latest.created_at DESC, latest.id DESC LIMIT 1)
	`, ids...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		update, err := scanIncidentUpdate(rows)
		if err != nil {
			return err
		}
		byID[update.IncidentID].LatestUpdate = &update
	}
	return rows.Err()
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

func (s *Store) UpdateIncidentDescription(ctx context.Context, id int64, description string) (string, error) {
	err := s.DB.QueryRowContext(ctx, `
		UPDATE incidents SET description = ? WHERE id = ? RETURNING description
	`, strings.TrimSpace(description), id).Scan(&description)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return description, err
}

// ListIncidentUpdates returns timeline rows for an incident.
func (s *Store) ListIncidentUpdates(ctx context.Context, incidentID int64) ([]models.IncidentUpdate, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT `+incidentUpdateColumns+`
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
		update, err := scanIncidentUpdate(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, update)
	}
	return out, rows.Err()
}

const incidentUpdateColumns = "id, incident_id, status, message, created_at, severity, automatic"

func scanIncidentUpdate(row interface{ Scan(...any) error }) (models.IncidentUpdate, error) {
	var update models.IncidentUpdate
	var message, severity sql.NullString
	var created string
	err := row.Scan(&update.ID, &update.IncidentID, &update.Status, &message, &created, &severity, &update.Automatic)
	if err != nil {
		return update, err
	}
	update.Message = message.String
	update.Severity = severity.String
	update.CreatedAt, err = parseTime(created)
	return update, err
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
	State        string
	Severity     string
	Summary      string
	Recover      bool
	At           time.Time
	FailureScope *models.CheckFailureScope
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

	var scope string
	if evaluation.FailureScope != nil && evaluation.Severity != "" {
		encoded, marshalErr := json.Marshal(evaluation.FailureScope)
		if marshalErr != nil {
			return 0, false, marshalErr
		}
		scope = string(encoded)
	}

	var previous, openedAt, previousScope string
	err = tx.QueryRowContext(ctx, `
		SELECT id, severity, opened_at, failure_scope FROM incidents WHERE check_id = ? AND status = ?
		ORDER BY id DESC LIMIT 1
	`, checkID, models.IncidentOpen).Scan(&incidentID, &previous, &openedAt, &previousScope)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, false, err
	}

	var updateStatus, message string
	var updateSeverity any
	switch {
	case incidentID == 0 && enabled && evaluation.Severity != "":
		incidentID, err = tx.ExecInsertID(ctx, `
			INSERT INTO incidents (check_id, status, opened_at, summary, severity, peak_severity, failure_scope, peak_failure_scope)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		`, checkID, models.IncidentOpen, formatTime(evaluation.At), evaluation.Summary, evaluation.Severity, evaluation.Severity, scope, scope)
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
	case incidentID != 0 && evaluation.Severity != "" && (evaluation.Severity != previous || scope != previousScope):
		_, err = tx.ExecContext(ctx, `
			UPDATE incidents
			SET severity = ?, failure_scope = ?,
			    peak_failure_scope = CASE WHEN ? = 'major' OR peak_severity = ? THEN ? ELSE peak_failure_scope END,
			    peak_severity = CASE WHEN ? = 'major' THEN 'major' ELSE peak_severity END
			WHERE id = ?
		`, evaluation.Severity, scope, evaluation.Severity, evaluation.Severity, scope, evaluation.Severity, incidentID)
		if evaluation.Severity != previous {
			updateStatus, updateSeverity = models.IncidentUpdateMonitoring, evaluation.Severity
		}
	default:
		err = nil
	}
	if err != nil {
		return 0, false, err
	}
	if updateStatus != "" {
		_, err = tx.ExecContext(ctx, `
			INSERT INTO incident_updates (incident_id, status, message, severity, automatic) VALUES (?, ?, ?, ?, TRUE)
		`, incidentID, updateStatus, message, updateSeverity)
		if err != nil {
			return 0, false, err
		}
	}
	return incidentID, opened, tx.Commit()
}

var ErrInvalidIncidentUpdateStatus = errors.New("invalid update status")

func validIncidentUpdateStatus(status string) bool {
	switch status {
	case models.IncidentUpdateInvestigating, models.IncidentUpdateMonitoring, models.IncidentUpdateResolved:
		return true
	default:
		return false
	}
}

func (s *Store) CreateIncidentUpdate(ctx context.Context, incidentID int64, status, message string) (*models.IncidentUpdate, error) {
	status = strings.ToLower(strings.TrimSpace(status))
	if !validIncidentUpdateStatus(status) {
		return nil, ErrInvalidIncidentUpdateStatus
	}

	if _, err := s.GetIncident(ctx, incidentID); err != nil {
		return nil, err
	}

	update, err := scanIncidentUpdate(s.DB.QueryRowContext(ctx, `
		INSERT INTO incident_updates (incident_id, status, message)
		VALUES (?, ?, ?)
		RETURNING `+incidentUpdateColumns, incidentID, status, strings.TrimSpace(message)))
	if err != nil {
		return nil, err
	}
	return &update, nil
}

func (s *Store) EditIncidentUpdate(ctx context.Context, incidentID, updateID int64, status, message string) (*models.IncidentUpdate, error) {
	status = strings.ToLower(strings.TrimSpace(status))
	if !validIncidentUpdateStatus(status) {
		return nil, ErrInvalidIncidentUpdateStatus
	}
	update, err := scanIncidentUpdate(s.DB.QueryRowContext(ctx, `
		UPDATE incident_updates SET status = ?, message = ?
		WHERE incident_id = ? AND id = ? AND NOT automatic
		RETURNING `+incidentUpdateColumns, status, strings.TrimSpace(message), incidentID, updateID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &update, nil
}

func (s *Store) DeleteIncidentUpdate(ctx context.Context, incidentID, updateID int64) error {
	var deletedID int64
	err := s.DB.QueryRowContext(ctx, `
		DELETE FROM incident_updates WHERE incident_id = ? AND id = ? AND NOT automatic RETURNING id
	`, incidentID, updateID).Scan(&deletedID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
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
	_, err = s.DB.ExecContext(ctx, `
		INSERT INTO incident_updates (incident_id, status, message, automatic)
		VALUES (?, ?, ?, TRUE)
	`, incidentID, models.IncidentUpdateMonitoring, strings.TrimSpace(message))
	return err
}
