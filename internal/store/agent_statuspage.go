package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/omidfarhang/status-omid-dev/internal/models"
)

// GetAgentStatusPageConfig returns the per-agent optional status page settings.
func (s *Store) GetAgentStatusPageConfig(ctx context.Context, agentID int64) (*models.AgentStatusPageConfig, error) {
	var raw string
	err := s.DB.QueryRowContext(ctx, `
		SELECT status_page_config_json FROM agents WHERE id = ?
	`, agentID).Scan(&raw)
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	cfg := parseAgentStatusPageJSON(raw)
	return &cfg, nil
}

// UpdateAgentStatusPageConfig stores status page settings and bumps the agent's config_version
// so connected agents receive a new snapshot.
func (s *Store) UpdateAgentStatusPageConfig(ctx context.Context, agentID int64, cfg models.AgentStatusPageConfig) (*models.AgentStatusPageConfig, error) {
	normalized, err := normalizeAgentStatusPage(cfg)
	if err != nil {
		return nil, err
	}

	assigned, err := s.agentAssignedCheckIDs(ctx, agentID)
	if err != nil {
		return nil, err
	}
	assignedSet := map[int64]struct{}{}
	for _, id := range assigned {
		assignedSet[id] = struct{}{}
	}
	for _, id := range normalized.CheckIDs {
		if _, ok := assignedSet[id]; !ok {
			return nil, fmt.Errorf("check %d is not assigned to this agent", id)
		}
	}

	payload, err := json.Marshal(normalized)
	if err != nil {
		return nil, err
	}

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx, `
		UPDATE agents SET status_page_config_json = ?
		WHERE id = ?
	`, string(payload), agentID)
	if err != nil {
		return nil, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return nil, ErrNotFound
	}
	if err := bumpConfigVersionsTx(ctx, tx, []int64{agentID}); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetAgentStatusPageConfig(ctx, agentID)
}

func parseAgentStatusPageJSON(raw string) models.AgentStatusPageConfig {
	cfg := models.DefaultAgentStatusPageConfig()
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "{}" {
		return cfg
	}
	var parsed models.AgentStatusPageConfig
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return cfg
	}
	out, err := normalizeAgentStatusPage(parsed)
	if err != nil {
		return cfg
	}
	return out
}

func normalizeAgentStatusPage(cfg models.AgentStatusPageConfig) (models.AgentStatusPageConfig, error) {
	out := models.DefaultAgentStatusPageConfig()
	out.Enabled = cfg.Enabled
	out.Title = strings.TrimSpace(cfg.Title)
	if out.Title == "" {
		out.Title = "Status"
	}
	out.Blurb = strings.TrimSpace(cfg.Blurb)
	out.ListenAddr = strings.TrimSpace(cfg.ListenAddr)
	if out.ListenAddr == "" {
		out.ListenAddr = "0.0.0.0:8090"
	}
	if out.Enabled {
		if err := validateListenAddr(out.ListenAddr); err != nil {
			return out, fmt.Errorf("listen_addr: %w", err)
		}
	}
	if cfg.CheckIDs == nil {
		out.CheckIDs = []int64{}
	} else {
		seen := map[int64]struct{}{}
		out.CheckIDs = make([]int64, 0, len(cfg.CheckIDs))
		for _, id := range cfg.CheckIDs {
			if id <= 0 {
				continue
			}
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			out.CheckIDs = append(out.CheckIDs, id)
		}
	}
	out.BrandName = strings.TrimSpace(cfg.BrandName)
	out.LogoURL = strings.TrimSpace(cfg.LogoURL)
	out.FaviconURL = strings.TrimSpace(cfg.FaviconURL)
	out.RefreshIntervalSec = cfg.RefreshIntervalSec
	out.DefaultInterval = cfg.DefaultInterval
	out.AllowedIntervals = cfg.AllowedIntervals
	out.DefaultWindow = cfg.DefaultWindow
	out.AllowedWindows = cfg.AllowedWindows
	if err := NormalizeAgentHistorySettings(&out); err != nil {
		return out, err
	}
	return out, nil
}

func validateListenAddr(addr string) error {
	// Accept ":8090", "0.0.0.0:8090", "127.0.0.1:8090", "[::1]:8090".
	if !strings.Contains(addr, ":") {
		return fmt.Errorf("must include port (e.g. 0.0.0.0:8090)")
	}
	last := strings.LastIndex(addr, ":")
	if last < 0 || last == len(addr)-1 {
		return fmt.Errorf("invalid listen address %q", addr)
	}
	port := addr[last+1:]
	if port == "" {
		return fmt.Errorf("port is required")
	}
	for _, c := range port {
		if c < '0' || c > '9' {
			return fmt.Errorf("port must be numeric")
		}
	}
	return nil
}
