package store

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
)

type MonitoringFilter struct {
	ListChecksFilter
	Options      CheckStatsOpts
	CheckIDs     []int64
	AgentIDs     []int64
	State        string
	Sort         string
	Desc         bool
	ProblemsOnly bool
}

type MonitoringRange struct {
	Start time.Time `json:"range_start"`
	End   time.Time `json:"range_end"`
}

func (filter MonitoringFilter) Range(now time.Time) (MonitoringRange, error) {
	_, start, end, _, err := resolveCheckStatsRange(filter.Options, now)
	return MonitoringRange{Start: start, End: end}, err
}

type MonitoringRow struct {
	CheckID   int64      `json:"check_id"`
	CheckName string     `json:"check_name"`
	AgentID   int64      `json:"agent_id"`
	AgentName string     `json:"agent_name"`
	LastProbe *time.Time `json:"last_probe_at"`
	State     string     `json:"state"`
	Latest    *int       `json:"latest_ms"`
	Average   *float64   `json:"average_ms"`
	Uptime    *float64   `json:"uptime_pct"`
	Failures  int        `json:"failed_probes"`
	Peak      int        `json:"check_peak_ms"`
}

func (filter MonitoringFilter) assignments() (string, []any) {
	query := ` FROM check_assignments ca
 JOIN checks c ON c.id = ca.check_id
 JOIN agents a ON a.id = ca.agent_id
 WHERE 1=1`
	var args []any
	for column, ids := range map[string][]int64{"c.id": filter.CheckIDs, "a.id": filter.AgentIDs} {
		if len(ids) == 0 {
			continue
		}
		query += " AND " + column + " IN (?" + strings.Repeat(",?", len(ids)-1) + ")"
		for _, id := range ids {
			args = append(args, id)
		}
	}
	query, args = appendTeamACL(query, args, filter.ApplyTeamACL, filter.TeamIDs, "c.team_id")
	return appendTeamACL(query, args, filter.ApplyTeamACL, filter.TeamIDs, "a.team_id")
}

func (store *Store) ListMonitoring(ctx context.Context, filter MonitoringFilter, bounds MonitoringRange) ([]MonitoringRow, int, error) {
	scope, args := filter.assignments()
	var total int
	order := map[string]string{"status": "priority", "uptime": "uptime", "latest": "latest", "average": "average", "check": "check_name", "agent": "agent_name"}[filter.Sort]
	if order == "" {
		order = "priority"
	}
	direction := " ASC"
	if filter.Desc {
		direction = " DESC"
	}
	readings := `SELECT assignment.*, runtime.last_latency_ms AS latest, runtime.last_checked_at AS last_probe,
 CASE WHEN assignment.online = 0 THEN 2
 WHEN runtime.last_ok IS NULL THEN 3
 WHEN runtime.last_ok = 0 THEN 0
 WHEN substr(lower(trim(runtime.last_message)),1,8) = 'ssl_warn' THEN 1
 ELSE 4 END AS priority
 FROM assignments assignment
 LEFT JOIN check_runtime runtime ON runtime.check_id = assignment.check_id AND runtime.agent_id = assignment.agent_id`
	if !filter.Options.End.IsZero() || !filter.Options.From.IsZero() {
		readings = `SELECT assignment.*, probe.latency_ms AS latest, probe.checked_at AS last_probe,
 CASE WHEN probe.ok IS NULL THEN 3
 WHEN probe.ok = 0 THEN 0
 WHEN substr(lower(trim(probe.message)),1,8) = 'ssl_warn' THEN 1
 ELSE 4 END AS priority
 FROM assignments assignment
 LEFT JOIN results probe ON probe.id = (
 SELECT id FROM results WHERE check_id = assignment.check_id AND agent_id = assignment.agent_id
 AND checked_at >= ? AND checked_at < ? ORDER BY checked_at DESC, id DESC LIMIT 1)`
		args = append(args, formatTime(bounds.Start), formatTime(bounds.End))
	}
	query := `WITH assignments AS (
 SELECT c.id AS check_id, c.name AS check_name, a.id AS agent_id, a.name AS agent_name, a.online` + scope + `
 ), readings AS (` + readings + `), metrics AS (
 SELECT results.check_id, results.agent_id, 100.0 * SUM(results.ok) / COUNT(*) AS uptime,
 SUM(CASE WHEN results.ok = 0 THEN 1 ELSE 0 END) AS failures,
 MAX(CASE WHEN results.ok = 1 THEN results.latency_ms END) AS peak,
 AVG(CASE WHEN results.ok = 1 THEN results.latency_ms END) AS average
 FROM results JOIN assignments ON assignments.check_id = results.check_id AND assignments.agent_id = results.agent_id
 WHERE results.checked_at >= ? AND results.checked_at < ?
 GROUP BY results.check_id, results.agent_id
 )
 SELECT check_id, check_name, agent_id, agent_name, priority, latest, uptime, average, last_probe,
 COALESCE(failures, 0), COALESCE(MAX(peak) OVER (PARTITION BY check_id), 0), COUNT(*) OVER ()
 FROM readings LEFT JOIN metrics USING (check_id, agent_id) WHERE 1=1`
	if filter.ProblemsOnly {
		query += " AND (priority IN (0, 1) OR failures > 0)"
	}
	switch filter.State {
	case "offline":
		query += " AND priority = 2"
	case "no_samples":
		query += " AND failures IS NULL"
	}
	aggregate := "MIN"
	if filter.Desc {
		aggregate = "MAX"
	}
	query += " ORDER BY " + aggregate + "(" + order + ") OVER (PARTITION BY check_id)" + direction +
		" NULLS LAST, check_name, check_id, " + order + direction + " NULLS LAST, agent_name, agent_id"
	args = append(args, formatTime(bounds.Start), formatTime(bounds.End))
	pageQuery, pageArgs := appendLimitOffset(query, args, filter.Limit, filter.Offset)
	rows, err := store.DB.QueryContext(ctx, pageQuery, pageArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := []MonitoringRow{}
	for rows.Next() {
		var item MonitoringRow
		var priority int
		var lastProbe sql.NullString
		if err := rows.Scan(&item.CheckID, &item.CheckName, &item.AgentID, &item.AgentName, &priority, &item.Latest, &item.Uptime, &item.Average, &lastProbe, &item.Failures, &item.Peak, &total); err != nil {
			return nil, 0, err
		}
		item.LastProbe, err = nullTime(lastProbe)
		if err != nil {
			return nil, 0, err
		}
		item.State = [...]string{"down", "warn", "offline", "no_samples", "up"}[priority]
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if len(items) == 0 && filter.Offset > 0 {
		err = store.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM ("+query+") AS filtered", args...).Scan(&total)
	}
	return items, total, err
}

func (store *Store) MonitoringHistory(ctx context.Context, filter MonitoringFilter, now time.Time) (*models.CheckStats, error) {
	scope, args := filter.assignments()
	var name string
	if err := store.DB.QueryRowContext(ctx, "SELECT a.name"+scope, args...).Scan(&name); err != nil {
		return nil, err
	}
	label, start, end, bucket, err := resolveCheckStatsRange(filter.Options, now)
	if err != nil {
		return nil, err
	}
	checkID, agentID := filter.CheckIDs[0], filter.AgentIDs[0]
	history, _, err := store.checkHistoryRange(ctx, checkID, start, end, bucket, label, agentID)
	if err != nil {
		return nil, err
	}
	latency, err := store.checkLatencySamples(ctx, checkID, agentID, start, end)
	if err != nil {
		return nil, err
	}
	return &models.CheckStats{RangeStart: start, RangeEnd: end, History: history, Latency: latency, HistoryWindow: label}, nil
}
