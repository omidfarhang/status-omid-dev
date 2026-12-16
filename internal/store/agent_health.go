package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/netip"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/omidfarhang/status-omid-dev/internal/models"
)

func (s *Store) ApplyAgentReport(ctx context.Context, id int64, version string, labels map[string]string, capabilities []string, sample *models.AgentHealthSample) error {
	if err := s.ApplyAgentHello(ctx, id, version, labels, capabilities); err != nil {
		return err
	}
	if sample == nil {
		return nil
	}
	now := time.Now()
	if sample.SampledAt.Before(now.Add(-models.AgentHealthFreshness)) || sample.SampledAt.After(now.Add(15*time.Second)) || len(sample.Disks) > models.AgentHealthMaxDisks {
		return nil
	}
	for _, disk := range sample.Disks {
		if !strings.HasPrefix(disk.Path, "/") || len(disk.Path) > 256 || strings.ContainsFunc(disk.Path, unicode.IsControl) {
			return nil
		}
	}
	for _, target := range []string{sample.DNSName, sample.HTTPSHost, sample.GatewayAddress, sample.GatewayIPv6Address} {
		if len(target) > 256 || strings.ContainsFunc(target, unicode.IsControl) {
			return nil
		}
	}
	if len(sample.DNSResolvers) > 3 || len(sample.DNSUpstreams) > models.AgentHealthMaxDNSUpstreams ||
		len(sample.HostDNSResolvers) > models.AgentHealthMaxHostDNSResolvers {
		return nil
	}
	for _, servers := range [][]string{sample.DNSResolvers, sample.DNSUpstreams, sample.HostDNSResolvers} {
		for _, resolver := range servers {
			if len(resolver) > 256 {
				return nil
			}
			if _, err := netip.ParseAddr(resolver); err != nil || strings.ContainsFunc(resolver, unicode.IsControl) {
				return nil
			}
		}
	}
	for _, failure := range []models.AgentProbeFailure{sample.DNSFailure, sample.HTTPSFailure, sample.GatewayFailure, sample.GatewayIPv6Failure} {
		if !failure.Valid() {
			return nil
		}
	}
	if sample.HTTPSStatus != 0 && (sample.HTTPSStatus < 100 || sample.HTTPSStatus > 999) {
		return nil
	}
	sampledAt := sample.SampledAt.UnixMilli()
	payload, err := json.Marshal(sample)
	if err != nil {
		return err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	previousSampleCutoff := sampledAt - (2 * models.AgentHealthSampleInterval).Milliseconds()
	result, err := tx.ExecContext(ctx, `
		UPDATE agents SET health_sampled_at = ?, health_json = ?,
			health_dns_failures = CASE WHEN ? THEN
				CASE WHEN health_sampled_at >= ? AND health_dns_failures >= ? THEN health_dns_failures
				     WHEN health_sampled_at >= ? THEN health_dns_failures + 1 ELSE 1 END
				ELSE 0 END,
			health_https_failures = CASE WHEN ? THEN
				CASE WHEN health_sampled_at >= ? AND health_https_failures >= ? THEN health_https_failures
				     WHEN health_sampled_at >= ? THEN health_https_failures + 1 ELSE 1 END
				ELSE 0 END
		WHERE id = ? AND (health_sampled_at IS NULL OR health_sampled_at < ?)
		  AND COALESCE(health_config_revision, '') = ?
	`, sampledAt, string(payload),
		sample.DNS != nil && !*sample.DNS, previousSampleCutoff, models.AgentHealthMaxFailThreshold, previousSampleCutoff,
		sample.HTTPS != nil && !*sample.HTTPS, previousSampleCutoff, models.AgentHealthMaxFailThreshold, previousSampleCutoff,
		id, sampledAt, sample.ConfigRevision)
	if err != nil {
		return err
	}
	updated, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if updated > 0 {
		_, err = tx.ExecContext(ctx, `
			INSERT INTO agent_health_samples (agent_id, bucket, sample_json)
			VALUES (?, ?, ?)
			ON CONFLICT (agent_id, bucket) DO UPDATE SET sample_json = excluded.sample_json
		`, id, healthBucket(sample.SampledAt), string(payload))
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func healthBucket(at time.Time) int64 {
	return at.Unix() / int64(models.AgentHealthSampleInterval/time.Second)
}

func (s *Store) LoadAgentHealth(ctx context.Context, agents []models.Agent, now time.Time) error {
	for start := 0; start < len(agents); start += 200 {
		page := agents[start:min(start+200, len(agents))]
		pageByID := make(map[int64]*models.Agent, len(page))
		args := make([]any, 0, len(page))
		for index := range page {
			agent := &page[index]
			pageByID[agent.ID] = agent
			args = append(args, agent.ID)
		}
		rows, err := s.DB.QueryContext(ctx, `
			SELECT id, health_json FROM agents
			WHERE health_json IS NOT NULL AND id IN (?`+strings.Repeat(", ?", len(args)-1)+`)`, args...)
		if err != nil {
			return err
		}
		err = func() error {
			defer rows.Close()
			for rows.Next() {
				var id int64
				var jsonData string
				if err := rows.Scan(&id, &jsonData); err != nil {
					return err
				}
				agent := pageByID[id]
				if err := json.Unmarshal([]byte(jsonData), &agent.Health); err != nil {
					return err
				}
				agent.HealthStale = !agent.Online || agent.Health.SampledAt.Before(now.Add(-models.AgentHealthFreshness))
			}
			return rows.Err()
		}()
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) AgentHealthHistory(ctx context.Context, id int64, since time.Time) ([]models.AgentHealthSample, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT sample_json FROM agent_health_samples
		WHERE agent_id = ? AND bucket >= ?
		ORDER BY bucket
	`, id, healthBucket(since))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var samples []models.AgentHealthSample
	for rows.Next() {
		var data string
		var sample models.AgentHealthSample
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(data), &sample); err != nil {
			return nil, err
		}
		if !sample.SampledAt.Before(since) {
			samples = append(samples, sample)
		}
	}
	return samples, rows.Err()
}

func (s *Store) PruneAgentHealthHistory(ctx context.Context, before time.Time) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM agent_health_samples WHERE bucket < ?`, healthBucket(before))
	return err
}

type AgentHealthTarget struct {
	DNSFailures   int
	HTTPSFailures int
	ID            int64
	Name          string
	Local         bool
	LastSeen      *time.Time
	Sample        models.AgentHealthSample
	Settings      *models.AgentHealthSettings
}

func (s *Store) AgentHealthTargets(ctx context.Context, since time.Time) ([]AgentHealthTarget, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT id, name, slug, last_seen, CASE WHEN health_sampled_at >= ? THEN health_json END, health_settings_json,
			health_dns_failures, health_https_failures
		FROM agents WHERE last_seen IS NOT NULL
	`, since.UnixMilli())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var targets []AgentHealthTarget
	for rows.Next() {
		var target AgentHealthTarget
		var slug, lastSeen, payload, settings sql.NullString
		if err := rows.Scan(&target.ID, &target.Name, &slug, &lastSeen, &payload, &settings, &target.DNSFailures, &target.HTTPSFailures); err != nil {
			return nil, err
		}
		target.Local = slug.String == "local"
		target.Settings, err = decodeAgentHealthSettings(settings)
		if err != nil {
			return nil, err
		}
		target.LastSeen, err = nullTime(lastSeen)
		if err != nil {
			return nil, err
		}
		if payload.Valid {
			if err := json.Unmarshal([]byte(payload.String), &target.Sample); err != nil {
				return nil, err
			}
		}
		targets = append(targets, target)
	}
	return targets, rows.Err()
}

func (s *Store) ObserveAgentHealth(ctx context.Context, agentID int64, condition, summary string, failed bool) error {
	if !failed {
		_, err := s.DB.ExecContext(ctx, `
			UPDATE agent_health_episodes SET phase = 'recovery', summary = ?
			WHERE agent_id = ? AND condition = ? AND phase = 'open'
		`, summary, agentID, condition)
		return err
	}
	_, err := s.DB.ExecContext(ctx, `
		INSERT INTO agent_health_episodes (agent_id, condition, episode, phase, summary)
		SELECT id, ?, ?, 'failure', ? FROM agents WHERE id = ?
		ON CONFLICT (agent_id, condition) DO NOTHING
	`, condition, uuid.NewString(), summary, agentID)
	return err
}

type AgentHealthEvent struct {
	AgentID   int64
	AgentName string
	Condition string
	Episode   string
	Phase     string
	Summary   string
}

func (s *Store) PendingAgentHealthEvents(ctx context.Context) ([]AgentHealthEvent, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT e.agent_id, a.name, e.condition, e.episode, e.phase, e.summary
		FROM agent_health_episodes e JOIN agents a ON a.id = e.agent_id
		WHERE e.phase != 'open'
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var events []AgentHealthEvent
	for rows.Next() {
		var event AgentHealthEvent
		if err := rows.Scan(&event.AgentID, &event.AgentName, &event.Condition, &event.Episode, &event.Phase, &event.Summary); err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, rows.Err()
}

func (s *Store) FinishAgentHealthEvent(ctx context.Context, event AgentHealthEvent) error {
	query := `UPDATE agent_health_episodes SET phase = 'open'`
	if event.Phase == "recovery" {
		query = `DELETE FROM agent_health_episodes`
	}
	_, err := s.DB.ExecContext(ctx, query+` WHERE agent_id = ? AND condition = ? AND episode = ? AND phase = ?`,
		event.AgentID, event.Condition, event.Episode, event.Phase)
	return err
}
