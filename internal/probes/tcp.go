package probes

import (
	"context"
	"fmt"
	"net"
	"strings"
	"time"
)

// TCPConfig is the JSON config for tcp checks.
type TCPConfig struct {
	Host string `json:"host"`
	Port int    `json:"port"`
}

// TCPRunner probes a TCP host:port connect.
type TCPRunner struct{}

func (TCPRunner) Run(ctx context.Context, configJSON string, timeout time.Duration) Outcome {
	cfg, err := decodeConfig[TCPConfig](configJSON)
	if err != nil {
		return Outcome{OK: false, Message: err.Error()}
	}
	cfg.Host = strings.TrimSpace(cfg.Host)
	if cfg.Host == "" {
		return Outcome{OK: false, Message: "host is required"}
	}
	if cfg.Port <= 0 || cfg.Port > 65535 {
		return Outcome{OK: false, Message: "port must be 1-65535"}
	}

	addr := net.JoinHostPort(cfg.Host, fmt.Sprintf("%d", cfg.Port))
	d := net.Dialer{Timeout: timeout}

	start := time.Now()
	conn, err := d.DialContext(ctx, "tcp", addr)
	latency := int(time.Since(start).Milliseconds())
	if err != nil {
		return Outcome{OK: false, LatencyMs: latency, Message: err.Error()}
	}
	_ = conn.Close()
	return Outcome{
		OK:        true,
		LatencyMs: latency,
		Message:   fmt.Sprintf("connected to %s", addr),
	}
}
