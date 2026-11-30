package models

import "time"

// Check states.
const (
	StateUp          = "up"
	StateDown        = "down"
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
	// Token is the plaintext enrollment token; set only on create/rotate responses, never persisted.
	Token string `json:"token,omitempty"`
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
	ID         string    `json:"id"`
	CheckID    int64     `json:"check_id"`
	AgentID    int64     `json:"agent_id"`
	AgentName  string    `json:"agent_name,omitempty"`
	OK         bool      `json:"ok"`
	LatencyMs  *int      `json:"latency_ms,omitempty"`
	Message    string    `json:"message,omitempty"`
	CheckedAt  time.Time `json:"checked_at"`
	CreatedAt  time.Time `json:"created_at,omitempty"`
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
}

// CheckDetail is check + per-agent runtime + recent results/incidents.
type CheckDetail struct {
	Check     Check          `json:"check"`
	Runtimes  []CheckRuntime `json:"runtimes"`
	Results   []Result       `json:"results"`
	Incidents []Incident     `json:"incidents"`
}

// PublicStatus is a stub payload for the public status page API.
type PublicStatus struct {
	Title       string `json:"title"`
	Blurb       string `json:"blurb"`
	Overall     string `json:"overall"`
	SetupNeeded bool   `json:"setup_needed,omitempty"`
	Message     string `json:"message,omitempty"`
}

// Overview is the admin overview payload.
type Overview struct {
	ChecksUp        int        `json:"checks_up"`
	ChecksDown      int        `json:"checks_down"`
	ChecksUnknown   int        `json:"checks_unknown"`
	ChecksMaintenance int      `json:"checks_maintenance"`
	AgentsOnline    int        `json:"agents_online"`
	AgentsOffline   int        `json:"agents_offline"`
	TopProblems     []Check    `json:"top_problems"`
	RecentIncidents []Incident `json:"recent_incidents"`
}
