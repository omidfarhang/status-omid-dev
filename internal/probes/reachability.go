package probes

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// AgentReachabilityConfig is stored on main for agent-to-agent checks.
// Main enriches config with ResolvedHost / ResolvedURL / ResolvedPort before agents run it.
type AgentReachabilityConfig struct {
	TargetAgentID  int64  `json:"target_agent_id"`
	Method         string `json:"method"` // icmp | tcp | http
	Port           int    `json:"port"`
	HTTPPath       string `json:"http_path"`
	ExpectedStatus int    `json:"expected_status"`
	Count          int    `json:"count"` // icmp packet count

	// Resolved by main from the target agent's probe_address.
	ResolvedHost string `json:"resolved_host,omitempty"`
	ResolvedPort int    `json:"resolved_port,omitempty"`
	ResolvedURL  string `json:"resolved_url,omitempty"`
}

// AgentReachabilityRunner probes a target agent via icmp/tcp/http using resolved address fields.
type AgentReachabilityRunner struct{}

func (AgentReachabilityRunner) Run(ctx context.Context, configJSON string, timeout time.Duration) Outcome {
	cfg, err := decodeConfig[AgentReachabilityConfig](configJSON)
	if err != nil {
		return Outcome{OK: false, Message: err.Error()}
	}
	method := strings.ToLower(strings.TrimSpace(cfg.Method))
	if method == "" {
		method = "icmp"
	}

	switch method {
	case "icmp":
		host := strings.TrimSpace(cfg.ResolvedHost)
		if host == "" {
			return Outcome{OK: false, Message: "resolved_host missing; target probe_address not configured?"}
		}
		inner, _ := json.Marshal(ICMPConfig{Host: host, Count: cfg.Count})
		out := ICMPRunner{}.Run(ctx, string(inner), timeout)
		out.Message = prefixReachability(out.Message)
		return out
	case "tcp":
		host := strings.TrimSpace(cfg.ResolvedHost)
		port := cfg.Port
		if port <= 0 {
			port = cfg.ResolvedPort
		}
		if host == "" || port <= 0 {
			return Outcome{OK: false, Message: "resolved host/port missing; set target probe_address (host:port) or config.port"}
		}
		inner, _ := json.Marshal(TCPConfig{Host: host, Port: port})
		out := TCPRunner{}.Run(ctx, string(inner), timeout)
		out.Message = prefixReachability(out.Message)
		return out
	case "http", "https":
		u := strings.TrimSpace(cfg.ResolvedURL)
		if u == "" {
			return Outcome{OK: false, Message: "resolved_url missing; set target probe_address to a URL or host:port"}
		}
		expected := cfg.ExpectedStatus
		if expected == 0 {
			expected = 200
		}
		inner, _ := json.Marshal(HTTPConfig{URL: u, Method: "GET", ExpectedStatus: expected})
		out := HTTPRunner{}.Run(ctx, string(inner), timeout)
		out.Message = prefixReachability(out.Message)
		return out
	default:
		return Outcome{OK: false, Message: fmt.Sprintf("unsupported reachability method %q", method)}
	}
}

func prefixReachability(msg string) string {
	if msg == "" {
		return "agent_reachability"
	}
	return "agent_reachability: " + msg
}

// ParsedProbeAddress is a normalized view of an agent's probe_address.
type ParsedProbeAddress struct {
	Host string
	Port int
	URL  string // set when input was (or could be built as) an HTTP(S) URL
}

// ParseProbeAddress accepts host, host:port, or http(s):// URL.
func ParseProbeAddress(raw string) (ParsedProbeAddress, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ParsedProbeAddress{}, fmt.Errorf("probe_address is empty")
	}

	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil {
			return ParsedProbeAddress{}, fmt.Errorf("invalid probe_address URL: %w", err)
		}
		if u.Hostname() == "" {
			return ParsedProbeAddress{}, fmt.Errorf("probe_address URL missing host")
		}
		port := 0
		if u.Port() != "" {
			port, _ = strconv.Atoi(u.Port())
		} else if u.Scheme == "https" {
			port = 443
		} else if u.Scheme == "http" {
			port = 80
		}
		return ParsedProbeAddress{Host: u.Hostname(), Port: port, URL: u.String()}, nil
	}

	host := raw
	port := 0
	if h, p, err := net.SplitHostPort(raw); err == nil {
		host = h
		port, _ = strconv.Atoi(p)
	} else if strings.Count(raw, ":") == 1 {
		// host:port without brackets
		parts := strings.SplitN(raw, ":", 2)
		if n, err := strconv.Atoi(parts[1]); err == nil {
			host = parts[0]
			port = n
		}
	}

	out := ParsedProbeAddress{Host: host, Port: port}
	if port > 0 {
		out.URL = fmt.Sprintf("http://%s", net.JoinHostPort(host, strconv.Itoa(port)))
	} else {
		out.URL = "http://" + host
	}
	return out, nil
}

// EnrichReachabilityConfig fills Resolved* fields from a target probe_address.
func EnrichReachabilityConfig(configJSON, probeAddress string) (string, error) {
	cfg, err := decodeConfig[AgentReachabilityConfig](configJSON)
	if err != nil {
		return "", err
	}
	parsed, err := ParseProbeAddress(probeAddress)
	if err != nil {
		return "", err
	}
	cfg.ResolvedHost = parsed.Host
	cfg.ResolvedPort = parsed.Port
	path := strings.TrimSpace(cfg.HTTPPath)
	if path == "" {
		path = "/"
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}

	method := strings.ToLower(strings.TrimSpace(cfg.Method))
	if method == "http" || method == "https" {
		if strings.Contains(probeAddress, "://") {
			u, err := url.Parse(parsed.URL)
			if err != nil {
				return "", err
			}
			if cfg.HTTPPath != "" {
				u.Path = path
			}
			cfg.ResolvedURL = u.String()
		} else {
			scheme := "http"
			if method == "https" {
				scheme = "https"
			}
			port := cfg.Port
			if port <= 0 {
				port = parsed.Port
			}
			if port <= 0 {
				if scheme == "https" {
					port = 443
				} else {
					port = 80
				}
			}
			cfg.ResolvedURL = fmt.Sprintf("%s://%s%s", scheme, net.JoinHostPort(parsed.Host, strconv.Itoa(port)), path)
		}
	} else {
		cfg.ResolvedURL = parsed.URL
	}

	b, err := json.Marshal(cfg)
	if err != nil {
		return "", err
	}
	return string(b), nil
}
