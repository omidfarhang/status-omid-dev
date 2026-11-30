package models

import "time"

// Check states.
const (
	StateUp          = "up"
	StateDown        = "down"
	StateWarn        = "warn" // e.g. SSL expiry within warn threshold (not DOWN)
	StateUnknown     = "unknown"
	StateMaintenance = "maintenance"
)

// Check types.
const (
	CheckTypeHTTP              = "http"
	CheckTypeTCP               = "tcp"
	CheckTypeICMP              = "icmp"
	CheckTypeDNS               = "dns"
	CheckTypeSSL               = "ssl"
	CheckTypeAgentReachability = "agent_reachability"
)

// Incident statuses.
const (
	IncidentOpen     = "open"
	IncidentResolved = "resolved"
)

// Incident timeline update statuses (investigating → monitoring → resolved).
const (
	IncidentUpdateInvestigating = "investigating"
	IncidentUpdateMonitoring    = "monitoring"
	IncidentUpdateResolved      = "resolved"
)

// Alert channel types.
const (
	AlertChannelSMTP    = "smtp"
	AlertChannelWebhook = "webhook"
)

// Alert rule triggers.
const (
	TriggerDown     = "down"
	TriggerRecovery = "recovery"
	TriggerSSLWarn  = "ssl_warn"
	TriggerSSLCrit  = "ssl_crit"
)

// User is an admin account.
type User struct {
	ID           int64     `json:"id"`
	Username     string    `json:"username"`
	PasswordHash string    `json:"-"`
	Theme        string    `json:"theme"`
	CreatedAt    time.Time `json:"created_at"`
}

// Session is a hashed opaque session cookie.
type Session struct {
	ID        int64
	UserID    int64
	TokenHash string
	ExpiresAt time.Time
	CreatedAt time.Time
}

// Setting is a key/value application setting.
type Setting struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// Agent is a local or remote checker.
type Agent struct {
	ID               int64      `json:"id"`
	Name             string     `json:"name"`
	Slug             *string    `json:"slug,omitempty"`
	LabelsJSON       string     `json:"labels_json"`
	Version          *string    `json:"version,omitempty"`
	LastSeen         *time.Time `json:"last_seen,omitempty"`
	Online           bool       `json:"online"`
	ProbeAddress     *string    `json:"probe_address,omitempty"`
	ConfigVersion    int64      `json:"config_version"`
	CreatedAt        time.Time  `json:"created_at"`
	AssignedCheckIDs []int64    `json:"assigned_check_ids,omitempty"`
	// StatusPage is the optional agent-local public status page config (pushed in snapshots).
	StatusPage *AgentStatusPageConfig `json:"status_page,omitempty"`
	// Token is the plaintext enrollment token; set only on create/rotate responses, never persisted.
	Token string `json:"token,omitempty"`
}

// AgentStatusPageConfig controls the optional read-only status page served by a remote agent.
// Disabled by default; when enabled the agent listens on ListenAddr and exposes only status.
type AgentStatusPageConfig struct {
	Enabled    bool    `json:"enabled"`
	ListenAddr string  `json:"listen_addr"`
	Title      string  `json:"title"`
	Blurb      string  `json:"blurb"`
	CheckIDs   []int64 `json:"check_ids"`
}

// DefaultAgentStatusPageConfig returns disabled settings with a sensible bind address.
func DefaultAgentStatusPageConfig() AgentStatusPageConfig {
	return AgentStatusPageConfig{
		Enabled:    false,
		ListenAddr: "127.0.0.1:8090",
		Title:      "Status",
		Blurb:      "",
		CheckIDs:   []int64{},
	}
}

// Check is a monitor definition.
type Check struct {
	ID            int64      `json:"id"`
	Name          string     `json:"name"`
	Type          string     `json:"type"`
	ConfigJSON    string     `json:"config_json"`
	IntervalSec   int        `json:"interval_sec"`
	TimeoutMs     int        `json:"timeout_ms"`
	Retries       int        `json:"retries"`
	FailThreshold int        `json:"fail_threshold"`
	MuteUntil     *time.Time `json:"mute_until,omitempty"`
	State         string     `json:"state"`
	CreatedAt     time.Time  `json:"created_at"`
	AgentIDs      []int64    `json:"agent_ids,omitempty"`
	Agents        []Agent    `json:"agents,omitempty"`
}

// CheckRuntime is the last per-agent outcome for a check.
type CheckRuntime struct {
	CheckID              int64      `json:"check_id"`
	AgentID              int64      `json:"agent_id"`
	AgentName            string     `json:"agent_name,omitempty"`
	ConsecutiveFailures  int        `json:"consecutive_failures"`
	ConsecutiveSuccesses int        `json:"consecutive_successes"`
	LastOK               *bool      `json:"last_ok,omitempty"`
	LastLatencyMs        *int       `json:"last_latency_ms,omitempty"`
	LastMessage          *string    `json:"last_message,omitempty"`
	LastCheckedAt        *time.Time `json:"last_checked_at,omitempty"`
}

// Result is one probe outcome.
type Result struct {
	ID        string    `json:"id"`
	CheckID   int64     `json:"check_id"`
	AgentID   int64     `json:"agent_id"`
	AgentName string    `json:"agent_name,omitempty"`
	OK        bool      `json:"ok"`
	LatencyMs *int      `json:"latency_ms,omitempty"`
	Message   string    `json:"message,omitempty"`
	CheckedAt time.Time `json:"checked_at"`
	CreatedAt time.Time `json:"created_at,omitempty"`
}

// Incident is an outage window for a check.
type Incident struct {
	ID         int64      `json:"id"`
	CheckID    int64      `json:"check_id"`
	CheckName  string     `json:"check_name,omitempty"`
	Status     string     `json:"status"`
	OpenedAt   time.Time  `json:"opened_at"`
	ResolvedAt *time.Time `json:"resolved_at,omitempty"`
	Summary    string     `json:"summary,omitempty"`
	// DurationSec is resolved_at-opened_at, or now-opened_at when still open.
	DurationSec int64 `json:"duration_sec,omitempty"`
	// ConfirmingAgents are agents that reported failures during the incident window.
	ConfirmingAgents []string `json:"confirming_agents,omitempty"`
}

// IncidentUpdate is a timeline row on an incident.
type IncidentUpdate struct {
	ID         int64     `json:"id"`
	IncidentID int64     `json:"incident_id"`
	Status     string    `json:"status"`
	Message    string    `json:"message,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

// IncidentDetail is an incident with timeline updates.
type IncidentDetail struct {
	Incident
	Updates []IncidentUpdate `json:"updates"`
}

// AlertChannel is an SMTP or webhook notification target.
type AlertChannel struct {
	ID         int64     `json:"id"`
	Type       string    `json:"type"`
	Name       string    `json:"name"`
	ConfigJSON string    `json:"config_json"`
	CreatedAt  time.Time `json:"created_at"`
}

// AlertRule maps triggers to channels with a cooldown.
type AlertRule struct {
	ID             int64     `json:"id"`
	Name           string    `json:"name"`
	Triggers       []string  `json:"triggers"`
	ChannelIDs     []int64   `json:"channel_ids"`
	TriggersJSON   string    `json:"-"`
	ChannelIDsJSON string    `json:"-"`
	CooldownSec    int       `json:"cooldown_sec"`
	Enabled        bool      `json:"enabled"`
	CreatedAt      time.Time `json:"created_at"`
}

// AlertEvent is an audit/dedupe row for a sent or skipped notification.
type AlertEvent struct {
	ID        int64     `json:"id"`
	DedupeKey string    `json:"dedupe_key"`
	RuleID    *int64    `json:"rule_id,omitempty"`
	ChannelID *int64    `json:"channel_id,omitempty"`
	Status    string    `json:"status"`
	Detail    string    `json:"detail,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// UptimeWindow is success rate over a time window.
type UptimeWindow struct {
	Window    string  `json:"window"`
	UptimePct float64 `json:"uptime_pct"`
	Total     int     `json:"total"`
	OK        int     `json:"ok"`
}

// LatencyPoint is one sample for latency charts.
type LatencyPoint struct {
	CheckedAt time.Time `json:"checked_at"`
	LatencyMs int       `json:"latency_ms"`
	OK        bool      `json:"ok"`
	AgentID   int64     `json:"agent_id,omitempty"`
}

// CheckStats is uptime + latency history for check detail.
type CheckStats struct {
	Uptime        []UptimeWindow  `json:"uptime"`
	Latency       []LatencyPoint  `json:"latency"`
	History       []HistoryBucket `json:"history,omitempty"`
	HistoryWindow string          `json:"history_window,omitempty"`
}

// CheckDetail is check + per-agent runtime + recent results/incidents.
type CheckDetail struct {
	Check     Check          `json:"check"`
	Runtimes  []CheckRuntime `json:"runtimes"`
	Results   []Result       `json:"results"`
	Incidents []Incident     `json:"incidents"`
	Stats     *CheckStats    `json:"stats,omitempty"`
}

// HistoryBucket is one day (or hour) of overview history.
type HistoryBucket struct {
	Bucket          string  `json:"bucket"`
	UptimePct       float64 `json:"uptime_pct"`
	ResultTotal     int     `json:"result_total"`
	ResultOK        int     `json:"result_ok"`
	IncidentsOpened int     `json:"incidents_opened"`
}

// Public-facing component / overall statuses (GitHub Status–like).
const (
	PublicOperational   = "operational"
	PublicDegraded      = "degraded"
	PublicPartialOutage = "partial_outage"
	PublicMajorOutage   = "major_outage"
	PublicMaintenance   = "maintenance"
	PublicUnknown       = "unknown"
)

// Day-strip cell statuses.
const (
	DayOperational = "operational"
	DayIncident    = "incident"
	DayNoData      = "no_data"
)

// StatusPageConfig is the admin-editable main status page settings.
type StatusPageConfig struct {
	Title    string  `json:"title"`
	Blurb    string  `json:"blurb"`
	CheckIDs []int64 `json:"check_ids"`
}

// PublicDayCell is one day in a component's ~90-day history strip.
type PublicDayCell struct {
	Date          string   `json:"date"`
	Status        string   `json:"status"` // operational | incident | no_data
	UptimePct     *float64 `json:"uptime_pct,omitempty"`
	IncidentCount int      `json:"incident_count,omitempty"`
}

// PublicComponent is one check row on the public status page.
type PublicComponent struct {
	ID       int64           `json:"id"`
	Name     string          `json:"name"`
	Status   string          `json:"status"` // operational | degraded | major_outage | maintenance | unknown
	State    string          `json:"state"`  // raw check state
	DayStrip []PublicDayCell `json:"day_strip"`
}

// PublicIncident is a past/open incident for the public page.
type PublicIncident struct {
	ID         int64            `json:"id"`
	CheckID    int64            `json:"check_id"`
	CheckName  string           `json:"check_name"`
	Status     string           `json:"status"`
	OpenedAt   time.Time        `json:"opened_at"`
	ResolvedAt *time.Time       `json:"resolved_at,omitempty"`
	Summary    string           `json:"summary,omitempty"`
	Updates    []IncidentUpdate `json:"updates"`
}

// PublicStatus is the unauthenticated public status page payload.
type PublicStatus struct {
	Title        string            `json:"title"`
	Blurb        string            `json:"blurb"`
	Overall      string            `json:"overall"`
	OverallLabel string            `json:"overall_label"`
	Components   []PublicComponent `json:"components"`
	Incidents    []PublicIncident  `json:"incidents"`
	SetupNeeded  bool              `json:"setup_needed,omitempty"`
	Message      string            `json:"message,omitempty"`
}

// Overview is the admin overview payload.
type Overview struct {
	ChecksUp          int             `json:"checks_up"`
	ChecksDown        int             `json:"checks_down"`
	ChecksWarn        int             `json:"checks_warn"`
	ChecksUnknown     int             `json:"checks_unknown"`
	ChecksMaintenance int             `json:"checks_maintenance"`
	AgentsOnline      int             `json:"agents_online"`
	AgentsOffline     int             `json:"agents_offline"`
	TopProblems       []Check         `json:"top_problems"`
	RecentIncidents   []Incident      `json:"recent_incidents"`
	History           []HistoryBucket `json:"history,omitempty"`
	HistoryWindow     string          `json:"history_window,omitempty"`
}
