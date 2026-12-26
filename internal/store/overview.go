package store

import (
	"context"
	"database/sql"
	"strings"

	"github.com/omidfarhang/status-omid-dev/internal/models"
)

func (s *Store) LoadOverviewDiagnostics(ctx context.Context, overview *models.Overview, scope ListAgentsFilter) error {
	overview.Problems = make(map[int64]*models.OverviewProblem)
	overview.OfflineAgents = []models.OfflineAgent{}
	if overview.AgentsOffline > 0 {
		if err := s.loadOfflineAgents(ctx, overview, scope); err != nil {
			return err
		}
	}
	if len(overview.TopProblems) == 0 {
		return nil
	}
	var args []any
	for _, check := range overview.TopProblems {
		overview.Problems[check.ID] = &models.OverviewProblem{}
		args = append(args, check.ID)
	}
	query := `SELECT assignment.check_id, agent.name, agent.online, checks.fail_threshold,
		COALESCE(runtime.consecutive_failures, 0), runtime.last_message, runtime.last_checked_at
		FROM check_assignments assignment
		JOIN checks ON checks.id = assignment.check_id
		JOIN agents agent ON agent.id = assignment.agent_id
		LEFT JOIN check_runtime runtime ON runtime.check_id = assignment.check_id AND runtime.agent_id = agent.id
		WHERE assignment.check_id IN (?` + strings.Repeat(",?", len(args)-1) + ")"
	query, args = appendTeamACL(query, args, scope.ApplyTeamACL, scope.TeamIDs, "agent.team_id")
	rows, err := s.DB.QueryContext(ctx, query+" ORDER BY agent.name", args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var checkID int64
		var name string
		var online, threshold, failures int
		var message, checked sql.NullString
		if err := rows.Scan(&checkID, &name, &online, &threshold, &failures, &message, &checked); err != nil {
			return err
		}
		problem := overview.Problems[checkID]
		problem.Locations++
		if online == 0 || !checked.Valid {
			continue
		}
		checkedAt, err := nullTime(checked)
		if err != nil {
			return err
		}
		if checkedAt == nil {
			continue
		}
		failing := failures >= threshold
		warning := strings.HasPrefix(strings.ToLower(strings.TrimSpace(message.String)), "ssl_warn")
		if failing {
			problem.Failing++
		}
		if problem.CheckedAt == nil || checkedAt.After(*problem.CheckedAt) {
			problem.CheckedAt = checkedAt
		}
		if failing && problem.Failing == 1 || warning && problem.Agent == "" {
			problem.Agent = name
			problem.Message = message.String
		}
	}
	return rows.Err()
}

func (s *Store) loadOfflineAgents(ctx context.Context, overview *models.Overview, scope ListAgentsFilter) error {
	query := `SELECT agent.id, agent.name, agent.last_seen, COUNT(checks.id)
		FROM agents agent
		LEFT JOIN check_assignments assignment ON assignment.agent_id = agent.id
		LEFT JOIN checks ON checks.id = assignment.check_id AND NOT EXISTS (
			SELECT 1 FROM check_assignments other
			JOIN agents peer ON peer.id = other.agent_id
			WHERE other.check_id = assignment.check_id AND peer.online = 1
		)`
	query, args := appendTeamACL(query, nil, scope.ApplyTeamACL, scope.TeamIDs, "checks.team_id")
	query, args = appendTeamACL(query+" WHERE agent.online = 0", args, scope.ApplyTeamACL, scope.TeamIDs, "agent.team_id")
	rows, err := s.DB.QueryContext(ctx, query+" GROUP BY agent.id, agent.name, agent.last_seen ORDER BY COUNT(checks.id) DESC, agent.name", args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var agent models.OfflineAgent
		var seen sql.NullString
		if err := rows.Scan(&agent.ID, &agent.Name, &seen, &agent.Uncovered); err != nil {
			return err
		}
		agent.LastSeen, err = nullTime(seen)
		if err != nil {
			return err
		}
		overview.OfflineAgents = append(overview.OfflineAgents, agent)
	}
	return rows.Err()
}
