package models

import "time"

const AgentHealthFreshness = 2 * time.Minute
const AgentHealthMaxDisks = 16

type AgentHealthSample struct {
	SampledAt      time.Time         `json:"sampled_at"`
	DNS            *bool             `json:"dns,omitempty"`
	HTTPS          *bool             `json:"https,omitempty"`
	Gateway        *bool             `json:"gateway,omitempty"`
	Scope          string            `json:"scope,omitempty"`
	Disks          []AgentHealthDisk `json:"disks,omitempty"`
	Memory         *bool             `json:"memory,omitempty"`
	CPU            *bool             `json:"cpu,omitempty"`
	CPUPercent     *float64          `json:"cpu_percent,omitempty"`
	CPUPressure    *float64          `json:"cpu_pressure,omitempty"`
	MemoryPressure *float64          `json:"memory_pressure,omitempty"`
	RAM            *AgentHealthUsage `json:"ram,omitempty"`
	Swap           *AgentHealthUsage `json:"swap,omitempty"`
	DNSName        string            `json:"dns_name,omitempty"`
	HTTPSHost      string            `json:"https_host,omitempty"`
	GatewayAddress string            `json:"gateway_address,omitempty"`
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
