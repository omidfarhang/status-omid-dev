package agentws

import (
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
)

// Wire message types (JSON `type` field).
const (
	TypeHello          = "hello"
	TypeHeartbeat      = "heartbeat"
	TypeResult         = "result"
	TypeAck            = "ack"
	TypeConfigSnapshot = "config_snapshot"
	TypeConfigUpdated  = "config_updated"
	TypePing           = "ping"
)

// Message is a bidirectional agent WebSocket envelope.
type Message struct {
	Type string `json:"type"`

	// hello / heartbeat
	Version      string                    `json:"version,omitempty"`
	Labels       map[string]string         `json:"labels,omitempty"`
	Capabilities []string                  `json:"capabilities,omitempty"`
	Health       *models.AgentHealthSample `json:"health,omitempty"`

	// config_snapshot
	ConfigVersion int64                         `json:"config_version,omitempty"`
	Checks        []models.Check                `json:"checks,omitempty"`
	StatusPage    *models.AgentStatusPageConfig `json:"status_page,omitempty"`
	HealthConfig  *models.AgentHealthConfig     `json:"health_config,omitempty"`

	// single result (agent → main)
	ID        string     `json:"id,omitempty"`
	CheckID   int64      `json:"check_id,omitempty"`
	OK        *bool      `json:"ok,omitempty"`
	LatencyMs int        `json:"latency_ms,omitempty"`
	Message   string     `json:"message,omitempty"`
	CheckedAt *time.Time `json:"checked_at,omitempty"`

	// ack (main → agent) for ingested result ids
	Acked []string `json:"acked,omitempty"`
}
