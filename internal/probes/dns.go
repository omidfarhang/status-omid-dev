package probes

import (
	"context"
	"fmt"
	"net"
	"strings"
	"time"
)

// DNSConfig is the JSON config for dns checks.
type DNSConfig struct {
	Name       string `json:"name"`
	RecordType string `json:"record_type"`
	Expected   string `json:"expected"`
	Server     string `json:"server"` // optional host:port of resolver
}

// DNSRunner resolves a DNS name and optionally matches an expected value.
type DNSRunner struct{}

func (DNSRunner) Run(ctx context.Context, configJSON string, timeout time.Duration) Outcome {
	cfg, err := decodeConfig[DNSConfig](configJSON)
	if err != nil {
		return Outcome{OK: false, Message: err.Error()}
	}
	cfg.Name = strings.TrimSpace(cfg.Name)
	if cfg.Name == "" {
		return Outcome{OK: false, Message: "name is required"}
	}
	recordType := strings.ToUpper(strings.TrimSpace(cfg.RecordType))
	if recordType == "" {
		recordType = "A"
	}

	resolver := &net.Resolver{PreferGo: true}
	if srv := strings.TrimSpace(cfg.Server); srv != "" {
		if !strings.Contains(srv, ":") {
			srv = net.JoinHostPort(srv, "53")
		}
		resolver.Dial = func(ctx context.Context, network, address string) (net.Conn, error) {
			d := net.Dialer{Timeout: timeout}
			return d.DialContext(ctx, "udp", srv)
		}
	}

	start := time.Now()
	values, err := lookupDNS(ctx, resolver, cfg.Name, recordType)
	latency := int(time.Since(start).Milliseconds())
	if err != nil {
		return Outcome{OK: false, LatencyMs: latency, Message: err.Error()}
	}
	if len(values) == 0 {
		return Outcome{OK: false, LatencyMs: latency, Message: fmt.Sprintf("no %s records for %s", recordType, cfg.Name)}
	}

	expected := strings.TrimSpace(cfg.Expected)
	if expected != "" {
		matched := false
		for _, v := range values {
			if strings.EqualFold(v, expected) || v == expected {
				matched = true
				break
			}
		}
		if !matched {
			return Outcome{
				OK:        false,
				LatencyMs: latency,
				Message:   fmt.Sprintf("expected %s %q, got %v", recordType, expected, values),
			}
		}
	}

	preview := values
	if len(preview) > 5 {
		preview = preview[:5]
	}
	return Outcome{
		OK:        true,
		LatencyMs: latency,
		Message:   fmt.Sprintf("%s %s → %s", recordType, cfg.Name, strings.Join(preview, ", ")),
	}
}

func lookupDNS(ctx context.Context, r *net.Resolver, name, recordType string) ([]string, error) {
	switch recordType {
	case "A":
		ips, err := r.LookupIP(ctx, "ip4", name)
		if err != nil {
			return nil, err
		}
		out := make([]string, 0, len(ips))
		for _, ip := range ips {
			out = append(out, ip.String())
		}
		return out, nil
	case "AAAA":
		ips, err := r.LookupIP(ctx, "ip6", name)
		if err != nil {
			return nil, err
		}
		out := make([]string, 0, len(ips))
		for _, ip := range ips {
			out = append(out, ip.String())
		}
		return out, nil
	case "CNAME":
		cname, err := r.LookupCNAME(ctx, name)
		if err != nil {
			return nil, err
		}
		return []string{strings.TrimSuffix(cname, ".")}, nil
	case "TXT":
		txts, err := r.LookupTXT(ctx, name)
		if err != nil {
			return nil, err
		}
		return txts, nil
	case "MX":
		mxs, err := r.LookupMX(ctx, name)
		if err != nil {
			return nil, err
		}
		out := make([]string, 0, len(mxs))
		for _, mx := range mxs {
			out = append(out, strings.TrimSuffix(mx.Host, "."))
		}
		return out, nil
	default:
		return nil, fmt.Errorf("unsupported record_type %q (use A, AAAA, CNAME, TXT, MX)", recordType)
	}
}
