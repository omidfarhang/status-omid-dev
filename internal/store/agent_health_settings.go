package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"

	"github.com/google/uuid"
	"github.com/omidfarhang/status-omid-dev/internal/agenthealth"
	"github.com/omidfarhang/status-omid-dev/internal/models"
)

func decodeAgentHealthSettings(raw sql.NullString) (*models.AgentHealthSettings, error) {
	if !raw.Valid {
		return nil, nil
	}
	var settings models.AgentHealthSettings
	if err := json.Unmarshal([]byte(raw.String), &settings); err != nil {
		return nil, err
	}
	return &settings, nil
}

func (s *Store) GetAgentHealthSettings(ctx context.Context, id int64) (*models.AgentHealthSettings, error) {
	var raw sql.NullString
	if err := s.DB.QueryRowContext(ctx, `SELECT health_settings_json FROM agents WHERE id = ?`, id).Scan(&raw); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return decodeAgentHealthSettings(raw)
}

func (s *Store) UpdateAgentHealthSettings(ctx context.Context, id int64, settings models.AgentHealthSettings) (*models.AgentHealthSettings, error) {
	for _, threshold := range []int{settings.DNSFailThreshold, settings.HTTPSFailThreshold} {
		if threshold < 0 || threshold > models.AgentHealthMaxFailThreshold {
			return nil, fmt.Errorf("health failure thresholds must be between 1 and %d, or omitted for the default", models.AgentHealthMaxFailThreshold)
		}
	}
	config, err := agenthealth.NormalizeConfig(settings.AgentHealthConfig)
	if err != nil {
		return nil, err
	}
	config.DefaultHTTPSURL = ""
	settings.AgentHealthConfig = config
	old, err := s.GetAgentHealthSettings(ctx, id)
	if err != nil {
		return nil, err
	}
	settings.Revision = uuid.NewString()
	if old != nil {
		config.Revision = old.Revision
		if reflect.DeepEqual(config, old.AgentHealthConfig) && settings.DNSFailThreshold == old.DNSFailThreshold &&
			settings.HTTPSFailThreshold == old.HTTPSFailThreshold {
			return old, nil
		}
	}
	payload, err := json.Marshal(settings)
	if err != nil {
		return nil, err
	}
	var previous string
	if old != nil {
		previous = old.Revision
	}
	result, err := s.DB.ExecContext(ctx, `
		UPDATE agents SET health_settings_json = ?, health_config_revision = ?, config_version = config_version + 1,
			health_json = CASE WHEN COALESCE(health_config_revision, '') = ? THEN health_json END,
			health_sampled_at = CASE WHEN COALESCE(health_config_revision, '') = ? THEN health_sampled_at END
		WHERE id = ? AND COALESCE(health_config_revision, '') = ?
	`, string(payload), settings.Revision, settings.Revision, settings.Revision, id, previous)
	if err != nil {
		return nil, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return nil, err
	}
	if count == 0 {
		return nil, fmt.Errorf("agent health settings changed; reload and try again")
	}
	return &settings, nil
}
