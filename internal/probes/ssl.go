package probes

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"strings"
	"time"
)

// SSLConfig is the JSON config for ssl expiry checks.
type SSLConfig struct {
	Host      string `json:"host"`
	Port      int    `json:"port"`
	WarnDays  int    `json:"warn_days"`
	CritDays  int    `json:"crit_days"`
	ServerName string `json:"server_name"` // optional SNI override
}

// SSLRunner connects via TLS and evaluates certificate remaining lifetime.
type SSLRunner struct{}

func (SSLRunner) Run(ctx context.Context, configJSON string, timeout time.Duration) Outcome {
	cfg, err := decodeConfig[SSLConfig](configJSON)
	if err != nil {
		return Outcome{OK: false, Message: err.Error()}
	}
	cfg.Host = strings.TrimSpace(cfg.Host)
	if cfg.Host == "" {
		return Outcome{OK: false, Message: "host is required"}
	}
	port := cfg.Port
	if port <= 0 {
		port = 443
	}
	if port > 65535 {
		return Outcome{OK: false, Message: "port must be 1-65535"}
	}
	warnDays, critDays := cfg.WarnDays, cfg.CritDays
	if warnDays == 0 && critDays == 0 {
		warnDays, critDays = 30, 7
	} else {
		if warnDays <= 0 {
			warnDays = 30
		}
		if critDays < 0 {
			critDays = 0
		}
	}
	if critDays > warnDays {
		critDays = warnDays
	}

	serverName := strings.TrimSpace(cfg.ServerName)
	if serverName == "" {
		serverName = cfg.Host
	}

	addr := net.JoinHostPort(cfg.Host, fmt.Sprintf("%d", port))
	d := tls.Dialer{
		NetDialer: &net.Dialer{Timeout: timeout},
		Config: &tls.Config{
			ServerName:         serverName,
			InsecureSkipVerify: true, // still inspect peer certs; expiry is the check
			MinVersion:         tls.VersionTLS12,
		},
	}

	start := time.Now()
	conn, err := d.DialContext(ctx, "tcp", addr)
	latency := int(time.Since(start).Milliseconds())
	if err != nil {
		return Outcome{OK: false, LatencyMs: latency, Message: err.Error()}
	}
	defer conn.Close()

	tlsConn, ok := conn.(*tls.Conn)
	if !ok {
		return Outcome{OK: false, LatencyMs: latency, Message: "not a TLS connection"}
	}
	state := tlsConn.ConnectionState()
	if len(state.PeerCertificates) == 0 {
		return Outcome{OK: false, LatencyMs: latency, Message: "no peer certificates"}
	}
	cert := state.PeerCertificates[0]
	remaining := time.Until(cert.NotAfter)
	daysLeft := int(remaining.Hours() / 24)
	if remaining < 0 {
		daysLeft = -1
	}

	if daysLeft <= critDays {
		return Outcome{
			OK:        false,
			LatencyMs: latency,
			Message:   fmt.Sprintf("ssl_crit: %d days remaining (expires %s)", daysLeft, cert.NotAfter.UTC().Format(time.RFC3339)),
		}
	}
	if daysLeft <= warnDays {
		return Outcome{
			OK:        true,
			LatencyMs: latency,
			Message:   fmt.Sprintf("ssl_warn: %d days remaining (expires %s)", daysLeft, cert.NotAfter.UTC().Format(time.RFC3339)),
		}
	}
	return Outcome{
		OK:        true,
		LatencyMs: latency,
		Message:   fmt.Sprintf("ssl_ok: %d days remaining (expires %s)", daysLeft, cert.NotAfter.UTC().Format(time.RFC3339)),
	}
}
