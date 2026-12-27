package models

import (
	"strings"
	"time"
)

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
	CheckTypeHTTPChain         = "http_chain"
)

// Incident statuses.
const (
	IncidentOpen     = "open"
	IncidentMinor    = "minor"
	IncidentMajor    = "major"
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
	AlertChannelSMTP      = "smtp"
	AlertChannelWebhook   = "webhook"
	AlertChannelTelegram  = "telegram"
	AlertChannelSlack     = "slack"
	AlertChannelDiscord   = "discord"
	AlertChannelTeams     = "teams"
	AlertChannelPagerDuty = "pagerduty"
	AlertChannelOpsgenie  = "opsgenie"
	AlertChannelPushover  = "pushover"
	AlertChannelNtfy      = "ntfy"
)

// AlertChannelTypes lists supported channel types in display order.
func AlertChannelTypes() []string {
	return []string{
		AlertChannelSMTP,
		AlertChannelWebhook,
		AlertChannelTelegram,
		AlertChannelSlack,
		AlertChannelDiscord,
		AlertChannelTeams,
		AlertChannelPagerDuty,
		AlertChannelOpsgenie,
		AlertChannelPushover,
		AlertChannelNtfy,
	}
}

// IsAlertChannelType reports whether typ is a supported alert channel type.
func IsAlertChannelType(typ string) bool {
	for _, t := range AlertChannelTypes() {
		if t == typ {
			return true
		}
	}
	return false
}

// AlertChannelSecretFields lists top-level config keys that carry secrets for a channel type.
// Webhook header values are handled separately via SensitiveWebhookHeader.
func AlertChannelSecretFields(typ string) []string {
	switch typ {
	case AlertChannelSMTP:
		return []string{"password"}
	case AlertChannelTelegram:
		return []string{"bot_token"}
	case AlertChannelSlack, AlertChannelDiscord, AlertChannelTeams:
		return []string{"webhook_url"}
	case AlertChannelPagerDuty:
		return []string{"routing_key"}
	case AlertChannelOpsgenie:
		return []string{"api_key"}
	case AlertChannelPushover:
		return []string{"token", "user"}
	case AlertChannelNtfy:
		return []string{"token"}
	default:
		return nil
	}
}

// SensitiveWebhookHeader reports whether a webhook header name typically carries a secret
// (Authorization, API tokens, signing secrets). Used for API redaction and at-rest sealing.
func SensitiveWebhookHeader(name string) bool {
	lk := strings.ToLower(name)
	return strings.Contains(lk, "authorization") ||
		strings.Contains(lk, "token") ||
		strings.Contains(lk, "secret")
}

// Alert rule triggers.
const (
	TriggerDown        = "down"
	TriggerMinor       = "minor"
	TriggerRecovery    = "recovery"
	TriggerSSLWarn     = "ssl_warn"
	TriggerSSLCrit     = "ssl_crit"
	TriggerAgentHealth = "agent_health"
)

// User roles.
const (
	RoleAdmin  = "admin"
	RoleViewer = "viewer"
)

// Auth providers.
const (
	AuthProviderLocal = "local"
	AuthProviderOIDC  = "oidc"
	AuthProviderSAML  = "saml"
)

// User is an account that can sign in to the admin UI.
type User struct {
	ID              int64     `json:"id"`
	Username        string    `json:"username"`
	PasswordHash    string    `json:"-"`
	Theme           string    `json:"theme"`
	Timezone        string    `json:"timezone"`
	Role            string    `json:"role"`
	Email           string    `json:"email"`
	DisplayName     string    `json:"display_name"`
	AuthProvider    string    `json:"auth_provider"`
	ExternalSubject string    `json:"external_subject,omitempty"`
	Disabled        bool      `json:"disabled"`
	CreatedAt       time.Time `json:"created_at"`
	TeamIDs         []int64   `json:"team_ids,omitempty"`
	HasPassword     bool      `json:"has_password"`
	TotpEnabled     bool      `json:"totp_enabled"`
	PasskeyCount    int       `json:"passkey_count"`
}

// IsAdmin reports whether the user has the admin role.
func (u *User) IsAdmin() bool {
	return u != nil && u.Role == RoleAdmin && !u.Disabled
}

// IsViewer reports whether the user is a read-only viewer.
func (u *User) IsViewer() bool {
	return u != nil && u.Role == RoleViewer && !u.Disabled
}

// CanWrite reports whether the user may mutate configuration.
func (u *User) CanWrite() bool {
	return u.IsAdmin()
}

// Team groups users for optional ownership / ACL on checks and agents.
type Team struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	MemberIDs   []int64   `json:"member_ids,omitempty"`
	Members     []User    `json:"members,omitempty"`
}

// SSOConfig is the persisted SSO settings (stored as settings key sso_config).
type SSOConfig struct {
	LocalLoginEnabled bool       `json:"local_login_enabled"`
	DefaultRole       string     `json:"default_role"`
	OIDC              OIDCConfig `json:"oidc"`
	SAML              SAMLConfig `json:"saml"`
}

// OIDCConfig configures an OpenID Connect provider.
type OIDCConfig struct {
	Enabled      bool     `json:"enabled"`
	Issuer       string   `json:"issuer"`
	ClientID     string   `json:"client_id"`
	ClientSecret string   `json:"client_secret"`
	Scopes       []string `json:"scopes"`
}

// SAMLConfig configures a SAML 2.0 service provider.
type SAMLConfig struct {
	Enabled        bool   `json:"enabled"`
	IDPMetadataURL string `json:"idp_metadata_url"`
	IDPMetadataXML string `json:"idp_metadata_xml"`
	SPEntityID     string `json:"sp_entity_id"`
	// SPCertificatePEM / SPPrivateKeyPEM are auto-generated when empty and SAML is enabled.
	SPCertificatePEM string `json:"sp_certificate_pem,omitempty"`
	SPPrivateKeyPEM  string `json:"sp_private_key_pem,omitempty"`
}

// SSOPublicStatus is the unauthenticated view of available login methods.
type SSOPublicStatus struct {
	LocalLoginEnabled bool   `json:"local_login_enabled"`
	OIDCEnabled       bool   `json:"oidc_enabled"`
	SAMLEnabled       bool   `json:"saml_enabled"`
	DefaultRole       string `json:"default_role,omitempty"`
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
// Control direction: who initiates the control channel (WS preferred, HTTP fallback).
const (
	ControlDirectionMainToAgent = "main_to_agent"
	ControlDirectionAgentToMain = "agent_to_main"
)

// DefaultControlDirection for newly created remote agents.
const DefaultControlDirection = ControlDirectionMainToAgent

type Agent struct {
	ID               int64               `json:"id"`
	Name             string              `json:"name"`
	Slug             *string             `json:"slug,omitempty"`
	LabelsJSON       string              `json:"labels_json"`
	Version          *string             `json:"version,omitempty"`
	LastSeen         *time.Time          `json:"last_seen,omitempty"`
	Online           bool                `json:"online"`
	ProbeAddress     *string             `json:"probe_address,omitempty"`
	ControlDirection string              `json:"control_direction"`
	ControlAddress   *string             `json:"control_address,omitempty"`
	ConfigVersion    int64               `json:"config_version"`
	TeamID           *int64              `json:"team_id,omitempty"`
	CreatedAt        time.Time           `json:"created_at"`
	AssignedCheckIDs []int64             `json:"assigned_check_ids,omitempty"`
	Health           *AgentHealthSample  `json:"health,omitempty"`
	HealthStale      bool                `json:"health_stale,omitempty"`
	HealthHistory    []AgentHealthSample `json:"health_history,omitempty"`
	// StatusPage is the optional agent-local public status page config (pushed in snapshots).
	StatusPage *AgentStatusPageConfig `json:"status_page,omitempty"`
	// Token is the plaintext enrollment token; set only on create/rotate responses.
	// A copy is also stored server-side as token_secret for main→agent dialing
	// (envelope-encrypted at rest when SECRETS_ENCRYPTION_KEY is set; same KEK
	// also seals TOTP, SSO, and alert channel secrets).
	Token string `json:"token,omitempty"`
	// ExpectedVersion is main's build version; set on API responses for outdated checks.
	ExpectedVersion string `json:"expected_version,omitempty"`
	// Outdated is true when a remote agent's reported version is behind ExpectedVersion.
	Outdated bool `json:"outdated"`
}

// AgentStatusPageConfig controls the optional read-only status page served by a remote agent.
// The listener redirects to MainPublicURL when the local page is disabled.
// BrandName/LogoURL/FaviconURL are optional overrides; blank inherits instance Settings.
type AgentStatusPageConfig struct {
	Enabled            bool     `json:"enabled"`
	ListenAddr         string   `json:"listen_addr"`
	MainPublicURL      string   `json:"main_public_url,omitempty"`
	Title              string   `json:"title"`
	Blurb              string   `json:"blurb"`
	BrandName          string   `json:"brand_name,omitempty"`
	LogoURL            string   `json:"logo_url,omitempty"`
	FaviconURL         string   `json:"favicon_url,omitempty"`
	CheckIDs           []int64  `json:"check_ids"`
	RefreshIntervalSec int      `json:"refresh_interval_sec"`
	DefaultInterval    string   `json:"default_interval"`
	AllowedIntervals   []string `json:"allowed_intervals"`
	DefaultWindow      string   `json:"default_window"`
	AllowedWindows     []string `json:"allowed_windows"`
}

// DefaultAgentStatusPageConfig returns disabled settings with a sensible bind address.
func DefaultAgentStatusPageConfig() AgentStatusPageConfig {
	def := DefaultStatusPageSettings()
	return AgentStatusPageConfig{
		Enabled: false,
		// 0.0.0.0 so Docker -p 127.0.0.1:8090:8090 can reach the listener; host publish
		// should stay loopback. Prefer 127.0.0.1 only for bare-metal behind a local proxy.
		ListenAddr:         "0.0.0.0:8090",
		Title:              "Status",
		Blurb:              "",
		CheckIDs:           []int64{},
		RefreshIntervalSec: def.RefreshIntervalSec,
		DefaultInterval:    def.DefaultInterval,
		AllowedIntervals:   append([]string(nil), def.AllowedIntervals...),
		DefaultWindow:      def.DefaultWindow,
		AllowedWindows:     append([]string(nil), def.AllowedWindows...),
	}
}

// Check is a monitor definition.
type Check struct {
	ID                     int64      `json:"id"`
	Name                   string     `json:"name"`
	Type                   string     `json:"type"`
	ConfigJSON             string     `json:"config_json"`
	IntervalSec            int        `json:"interval_sec"`
	TimeoutMs              int        `json:"timeout_ms"`
	Retries                int        `json:"retries"`
	FailThreshold          int        `json:"fail_threshold"`
	IncidentLoggingEnabled bool       `json:"incident_logging_enabled"`
	MuteUntil              *time.Time `json:"mute_until,omitempty"`
	State                  string     `json:"state"`
	TeamID                 *int64     `json:"team_id,omitempty"`
	CreatedAt              time.Time  `json:"created_at"`
	AgentIDs               []int64    `json:"agent_ids,omitempty"`
	Agents                 []Agent    `json:"agents,omitempty"`
	// StatusStrip is optional per-bucket history for list views (not persisted).
	StatusStrip []PublicDayCell `json:"status_strip,omitempty"`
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

type CheckFailureScope struct {
	Locations     []string `json:"locations"`
	AssignedCount int      `json:"assigned_count"`
}

func (scope *CheckFailureScope) AllLocationsDown() bool {
	return scope != nil && scope.AssignedCount > 0 && len(scope.Locations) == scope.AssignedCount
}

// Incident is an outage window for a check.
type Incident struct {
	ID           int64              `json:"id"`
	CheckID      int64              `json:"check_id"`
	CheckName    string             `json:"check_name,omitempty"`
	Status       string             `json:"status"`
	Severity     string             `json:"severity"`
	PeakSeverity string             `json:"peak_severity"`
	OpenedAt     time.Time          `json:"opened_at"`
	ResolvedAt   *time.Time         `json:"resolved_at,omitempty"`
	Summary      string             `json:"summary,omitempty"`
	Description  string             `json:"description,omitempty"`
	FailureScope *CheckFailureScope `json:"failure_scope,omitempty"`
	// DurationSec is resolved_at-opened_at, or now-opened_at when still open.
	DurationSec int64 `json:"duration_sec,omitempty"`
	// ConfirmingAgents are agents that reported failures during the incident window.
	ConfirmingAgents []string        `json:"confirming_agents,omitempty"`
	LatestUpdate     *IncidentUpdate `json:"latest_update,omitempty"`
}

// IncidentUpdate is a timeline row on an incident.
type IncidentUpdate struct {
	ID         int64     `json:"id"`
	IncidentID int64     `json:"incident_id"`
	Status     string    `json:"status"`
	Severity   string    `json:"severity,omitempty"`
	Message    string    `json:"message,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
	Automatic  bool      `json:"automatic,omitempty"`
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
	AgentID        *int64    `json:"agent_id,omitempty"`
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

// AlertEventView is a delivery-history row enriched for the admin UI.
type AlertEventView struct {
	ID          int64     `json:"id"`
	Status      string    `json:"status"`
	Detail      string    `json:"detail,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	RuleID      *int64    `json:"rule_id,omitempty"`
	ChannelID   *int64    `json:"channel_id,omitempty"`
	RuleName    string    `json:"rule_name,omitempty"`
	ChannelName string    `json:"channel_name,omitempty"`
	Trigger     string    `json:"trigger,omitempty"`
	CheckID     *int64    `json:"check_id,omitempty"`
}

// Maintenance recurrence values (empty = one-shot).
const (
	RecurrenceNone    = ""
	RecurrenceDaily   = "daily"
	RecurrenceWeekly  = "weekly"
	RecurrenceMonthly = "monthly"
)

// MaintenanceWindow is a scheduled (optionally recurring) maintenance period.
// Empty CheckIDs means all checks. Coexists with per-check mute_until.
type MaintenanceWindow struct {
	ID              int64      `json:"id"`
	Title           string     `json:"title"`
	Description     string     `json:"description"`
	StartsAt        time.Time  `json:"starts_at"`
	EndsAt          time.Time  `json:"ends_at"`
	Timezone        string     `json:"timezone"`
	Recurrence      string     `json:"recurrence"`
	RecurrenceUntil *time.Time `json:"recurrence_until,omitempty"`
	Enabled         bool       `json:"enabled"`
	CreatedAt       time.Time  `json:"created_at"`
	CheckIDs        []int64    `json:"check_ids"`
	// Active is set when listing with a reference time (API convenience).
	Active bool `json:"active,omitempty"`
}

// PublicMaintenanceWindow is a scheduled window shown on the public status page.
type PublicMaintenanceWindow struct {
	ID          int64     `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description,omitempty"`
	StartsAt    time.Time `json:"starts_at"`
	EndsAt      time.Time `json:"ends_at"`
	Timezone    string    `json:"timezone"`
	Recurrence  string    `json:"recurrence,omitempty"`
	Active      bool      `json:"active"`
	CheckIDs    []int64   `json:"check_ids"`
	CheckNames  []string  `json:"check_names,omitempty"`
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
	Message   string    `json:"message,omitempty"`
}

// CheckLocationStats is per-agent (location) history for check detail.
type CheckLocationStats struct {
	AgentID   int64           `json:"agent_id"`
	AgentName string          `json:"agent_name"`
	History   []HistoryBucket `json:"history"`
	Latency   []LatencyPoint  `json:"latency,omitempty"`
}

// CheckStats is uptime + latency history for check detail.
type CheckStats struct {
	Uptime        []UptimeWindow       `json:"uptime"`
	Latency       []LatencyPoint       `json:"latency"`
	History       []HistoryBucket      `json:"history,omitempty"`
	HistoryWindow string               `json:"history_window,omitempty"`
	RangeStart    time.Time            `json:"range_start,omitempty"`
	RangeEnd      time.Time            `json:"range_end,omitempty"`
	Locations     []CheckLocationStats `json:"locations,omitempty"`
}

// CheckDetail is check + per-agent runtime + recent results/incidents.
type CheckDetail struct {
	RetentionDays int            `json:"retention_days,omitempty"`
	Check         Check          `json:"check"`
	Runtimes      []CheckRuntime `json:"runtimes"`
	Results       []Result       `json:"results"`
	Incidents     []Incident     `json:"incidents"`
	Stats         *CheckStats    `json:"stats,omitempty"`
}

// HistoryBucket is one day (or hour) of overview history.
type HistoryBucket struct {
	Bucket          string  `json:"bucket"`
	Start           string  `json:"start,omitempty"`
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
	PublicLimitedData   = "limited_data"
)

// Day-strip cell statuses.
const (
	DayOperational = "operational"
	DayDegraded    = "degraded" // some agents up, some down in the bucket
	DayIncident    = "incident"
	DayNoData      = "no_data"
)

// Status page history intervals and windows.
const (
	StatusIntervalRealtime = "realtime"
	StatusInterval1m       = "1m"
	StatusInterval3m       = "3m"
	StatusInterval5m       = "5m"
	StatusInterval10m      = "10m"
	StatusInterval15m      = "15m"
	StatusInterval1h       = "1h"
	StatusInterval3h       = "3h"
	StatusInterval6h       = "6h" // strip/history rollup (not a public-page setting)
	StatusInterval1d       = "1d"

	StatusWindow1h  = "1h"
	StatusWindow3h  = "3h"
	StatusWindow6h  = "6h"
	StatusWindow12h = "12h"
	StatusWindow24h = "24h"
	StatusWindow7d  = "7d"
	StatusWindow30d = "30d"
	StatusWindow90d = "90d"
)

// StatusPageGroup is an admin-defined section of published checks.
type StatusPageGroup struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	CheckIDs      []int64 `json:"check_ids"`
	CompareAgents bool    `json:"compare_agents"`
}

// StatusPageSettings controls refresh and history exposure for the public page.
type StatusPageSettings struct {
	RefreshIntervalSec int               `json:"refresh_interval_sec"`
	DefaultInterval    string            `json:"default_interval"`
	AllowedIntervals   []string          `json:"allowed_intervals"`
	DefaultWindow      string            `json:"default_window"`
	AllowedWindows     []string          `json:"allowed_windows"`
	Groups             []StatusPageGroup `json:"groups"`
}

// DefaultStatusPageSettings returns GitHub-like defaults (daily / 90d / 30s).
func DefaultStatusPageSettings() StatusPageSettings {
	return StatusPageSettings{
		RefreshIntervalSec: 30,
		DefaultInterval:    StatusInterval1d,
		AllowedIntervals:   []string{StatusInterval1d},
		DefaultWindow:      StatusWindow90d,
		AllowedWindows:     []string{StatusWindow90d},
		Groups:             []StatusPageGroup{},
	}
}

// StatusPageConfig is one admin-editable public status page.
type StatusPageConfig struct {
	ID         int64              `json:"id"`
	Slug       string             `json:"slug"`
	Title      string             `json:"title"`
	Blurb      string             `json:"blurb"`
	IsDefault  bool               `json:"is_default"`
	CustomHost string             `json:"custom_host,omitempty"`
	LogoURL    string             `json:"logo_url,omitempty"`
	FaviconURL string             `json:"favicon_url,omitempty"`
	CheckIDs   []int64            `json:"check_ids"`
	Settings   StatusPageSettings `json:"settings"`
}

// PublicDayCell is one bucket in a component's history strip.
// Date is the bucket start (YYYY-MM-DD for daily; RFC3339 for finer intervals).
type PublicDayCell struct {
	Date          string   `json:"date"`
	Status        string   `json:"status"` // operational | degraded | incident | no_data
	UptimePct     *float64 `json:"uptime_pct,omitempty"`
	IncidentCount int      `json:"incident_count,omitempty"`
}

// PublicAgentView is a per-agent breakdown under a public component (compat).
type PublicAgentView struct {
	ID       int64           `json:"id"`
	Name     string          `json:"name"`
	Status   string          `json:"status"`
	State    string          `json:"state"`
	DayStrip []PublicDayCell `json:"day_strip"`
}

// PublicLocationCheck is one check row under a public location (agent).
type PublicLocationCheck struct {
	ID       int64           `json:"id"`
	Name     string          `json:"name"`
	Status   string          `json:"status"`
	State    string          `json:"state"`
	DayStrip []PublicDayCell `json:"day_strip"`
}

// PublicLocation groups published checks by agent (location).
type PublicLocation struct {
	ID     int64                 `json:"id"`
	Name   string                `json:"name"`
	Status string                `json:"status"`
	State  string                `json:"state"`
	Checks []PublicLocationCheck `json:"checks"`
}

// PublicComponent is one check row on the public status page.
type PublicComponent struct {
	ID       int64             `json:"id"`
	Name     string            `json:"name"`
	Status   string            `json:"status"` // operational | degraded | major_outage | maintenance | unknown
	State    string            `json:"state"`  // raw check state
	GroupID  string            `json:"group_id,omitempty"`
	DayStrip []PublicDayCell   `json:"day_strip"`
	Agents   []PublicAgentView `json:"agents,omitempty"`
}

// PublicIncident is a past/open incident for the public page.
type PublicIncident struct {
	ID           int64              `json:"id"`
	CheckID      int64              `json:"check_id"`
	CheckName    string             `json:"check_name"`
	Status       string             `json:"status"`
	Severity     string             `json:"severity"`
	PeakSeverity string             `json:"peak_severity"`
	OpenedAt     time.Time          `json:"opened_at"`
	ResolvedAt   *time.Time         `json:"resolved_at,omitempty"`
	Summary      string             `json:"summary,omitempty"`
	Description  string             `json:"description,omitempty"`
	FailureScope *CheckFailureScope `json:"failure_scope,omitempty"`
	Updates      []IncidentUpdate   `json:"updates"`
}

// PublicStatusViewSettings is the visitor-facing subset of admin settings.
type PublicStatusViewSettings struct {
	RefreshIntervalSec int               `json:"refresh_interval_sec"`
	DefaultInterval    string            `json:"default_interval"`
	AllowedIntervals   []string          `json:"allowed_intervals"`
	DefaultWindow      string            `json:"default_window"`
	AllowedWindows     []string          `json:"allowed_windows"`
	Groups             []StatusPageGroup `json:"groups"`
	RetentionDays      int               `json:"retention_days,omitempty"`
}

// PublicStatus is the unauthenticated public status page payload.
type PublicStatus struct {
	ID                   int64                     `json:"id,omitempty"`
	Slug                 string                    `json:"slug,omitempty"`
	Title                string                    `json:"title"`
	Blurb                string                    `json:"blurb"`
	BrandName            string                    `json:"brand_name,omitempty"`
	LogoURL              string                    `json:"logo_url,omitempty"`
	FaviconURL           string                    `json:"favicon_url,omitempty"`
	Overall              string                    `json:"overall"`
	OverallLabel         string                    `json:"overall_label"`
	Components           []PublicComponent         `json:"components"`
	Locations            []PublicLocation          `json:"locations,omitempty"`
	Incidents            []PublicIncident          `json:"incidents"`
	ScheduledMaintenance []PublicMaintenanceWindow `json:"scheduled_maintenance,omitempty"`
	PastMaintenance      []PublicMaintenanceWindow `json:"past_maintenance,omitempty"`
	SetupNeeded          bool                      `json:"setup_needed,omitempty"`
	Message              string                    `json:"message,omitempty"`
	Settings             PublicStatusViewSettings  `json:"settings"`
	Interval             string                    `json:"interval"`
	Window               string                    `json:"window"`
	End                  time.Time                 `json:"end"`
	GeneratedAt          time.Time                 `json:"generated_at"`
}

// Page is a paginated list envelope for admin list APIs.
type Page[T any] struct {
	Items  []T `json:"items"`
	Total  int `json:"total"`
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
}

// NewPage builds a page envelope. When requestedLimit <= 0 (unlimited), Limit equals Total.
func NewPage[T any](items []T, total, requestedLimit, offset int) Page[T] {
	if items == nil {
		items = []T{}
	}
	limit := requestedLimit
	if limit <= 0 {
		limit = total
	}
	if offset < 0 {
		offset = 0
	}
	return Page[T]{Items: items, Total: total, Limit: limit, Offset: offset}
}

type OverviewProblem struct {
	Locations int        `json:"locations"`
	Failing   int        `json:"failing"`
	Agent     string     `json:"agent,omitempty"`
	Message   string     `json:"message,omitempty"`
	CheckedAt *time.Time `json:"checked_at,omitempty"`
}

type OfflineAgent struct {
	ID        int64      `json:"id"`
	Name      string     `json:"name"`
	LastSeen  *time.Time `json:"last_seen,omitempty"`
	Uncovered int        `json:"uncovered"`
}

// Overview is the admin overview payload.
type Overview struct {
	Problems          map[int64]*OverviewProblem `json:"problems"`
	OfflineAgents     []OfflineAgent             `json:"offline_agents"`
	ChecksUp          int                        `json:"checks_up"`
	ChecksDown        int                        `json:"checks_down"`
	ChecksWarn        int                        `json:"checks_warn"`
	ChecksUnknown     int                        `json:"checks_unknown"`
	ChecksMaintenance int                        `json:"checks_maintenance"`
	AgentsOnline      int                        `json:"agents_online"`
	AgentsOffline     int                        `json:"agents_offline"`
	TopProblems       []Check                    `json:"top_problems"`
	RecentIncidents   []Incident                 `json:"recent_incidents"`
	History           []HistoryBucket            `json:"history,omitempty"`
	HistoryWindow     string                     `json:"history_window,omitempty"`
}
