package models

import "time"

const AgentHealthFreshness = 2 * time.Minute
const AgentHealthMaxDisks = 16
const AgentHealthMaxDNSUpstreams = 16
const AgentHealthMaxHostDNSResolvers = 16
const AgentHealthSampleInterval = 30 * time.Second
const AgentHealthHistoryRetention = 24 * time.Hour
const AgentHealthDefaultFailThreshold = 3
const AgentHealthMaxFailThreshold = 30

type AgentHealthConfig struct {
	DNSName         string   `json:"dns_name"`
	DNSResolver     string   `json:"dns_resolver,omitempty"`
	HTTPSURL        string   `json:"https_url"`
	Gateway         string   `json:"gateway"`
	Scope           string   `json:"scope"`
	Filesystems     []string `json:"filesystems"`
	Revision        string   `json:"revision,omitempty"`
	DefaultHTTPSURL string   `json:"default_https_url,omitempty"`
}

type AgentHealthSettings struct {
	AgentHealthConfig
	DNSFailThreshold   int `json:"dns_fail_threshold,omitempty"`
	HTTPSFailThreshold int `json:"https_fail_threshold,omitempty"`
}

type AgentHealthSample struct {
	ConfigRevision       string            `json:"config_revision,omitempty"`
	SampledAt            time.Time         `json:"sampled_at"`
	DNS                  *bool             `json:"dns,omitempty"`
	HTTPS                *bool             `json:"https,omitempty"`
	Gateway              *bool             `json:"gateway,omitempty"`
	Scope                string            `json:"scope,omitempty"`
	Disks                []AgentHealthDisk `json:"disks,omitempty"`
	Memory               *bool             `json:"memory,omitempty"`
	CPU                  *bool             `json:"cpu,omitempty"`
	CPUPercent           *float64          `json:"cpu_percent,omitempty"`
	CPUPressure          *float64          `json:"cpu_pressure,omitempty"`
	MemoryPressure       *float64          `json:"memory_pressure,omitempty"`
	RAM                  *AgentHealthUsage `json:"ram,omitempty"`
	Swap                 *AgentHealthUsage `json:"swap,omitempty"`
	DNSName              string            `json:"dns_name,omitempty"`
	DNSResolvers         []string          `json:"dns_resolvers,omitempty"`
	DNSUpstreams         []string          `json:"dns_upstreams,omitempty"`
	HostDNSResolvers     []string          `json:"host_dns_resolvers,omitempty"`
	HTTPSHost            string            `json:"https_host,omitempty"`
	GatewayAddress       string            `json:"gateway_address,omitempty"`
	GatewayIPv6Address   string            `json:"gateway_ipv6_address,omitempty"`
	GatewayIPv6          *bool             `json:"gateway_ipv6,omitempty"`
	DNSFailure           AgentProbeFailure `json:"dns_failure,omitempty"`
	HTTPSFailure         AgentProbeFailure `json:"https_failure,omitempty"`
	HTTPSStatus          int               `json:"https_status,omitempty"`
	GatewayFailure       AgentProbeFailure `json:"gateway_failure,omitempty"`
	GatewayIPv6Failure   AgentProbeFailure `json:"gateway_ipv6_failure,omitempty"`
	DNSLatencyMs         *int              `json:"dns_latency_ms,omitempty"`
	HTTPSLatencyMs       *int              `json:"https_latency_ms,omitempty"`
	GatewayLatencyMs     *int              `json:"gateway_latency_ms,omitempty"`
	GatewayIPv6LatencyMs *int              `json:"gateway_ipv6_latency_ms,omitempty"`
}

type AgentProbeFailure string

const (
	AgentProbeTimeout     AgentProbeFailure = "timeout"
	AgentProbeNameMissing AgentProbeFailure = "nameMissing"
	AgentProbeNoAddress   AgentProbeFailure = "noAddress"
	AgentProbeDNS         AgentProbeFailure = "dns"
	AgentProbeTLS         AgentProbeFailure = "tls"
	AgentProbeRefused     AgentProbeFailure = "refused"
	AgentProbeUnreachable AgentProbeFailure = "unreachable"
	AgentProbeConnection  AgentProbeFailure = "connection"
	AgentProbeHTTPStatus  AgentProbeFailure = "httpStatus"
	AgentProbePermission  AgentProbeFailure = "permission"
	AgentProbeNoReply     AgentProbeFailure = "noReply"
)

func (failure AgentProbeFailure) Valid() bool {
	switch failure {
	case "", AgentProbeTimeout, AgentProbeNameMissing, AgentProbeNoAddress, AgentProbeDNS, AgentProbeTLS,
		AgentProbeRefused, AgentProbeUnreachable, AgentProbeConnection, AgentProbeHTTPStatus, AgentProbePermission, AgentProbeNoReply:
		return true
	default:
		return false
	}
}

type AgentHealthUsage struct {
	UsedBytes  uint64  `json:"used_bytes"`
	TotalBytes *uint64 `json:"total_bytes,omitempty"`
}

type AgentHealthDisk struct {
	Path           string            `json:"path"`
	Low            bool              `json:"low"`
	Usage          *AgentHealthUsage `json:"usage,omitempty"`
	AvailableBytes *uint64           `json:"available_bytes,omitempty"`
}
