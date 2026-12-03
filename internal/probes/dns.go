package probes

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"time"
)

// StringList accepts a JSON string or array of strings (legacy single-value configs).
type StringList []string

func (s *StringList) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || string(b) == "null" {
		*s = nil
		return nil
	}
	if b[0] == '"' {
		var one string
		if err := json.Unmarshal(b, &one); err != nil {
			return err
		}
		*s = normalizeStringList(one)
		return nil
	}
	var many []string
	if err := json.Unmarshal(b, &many); err != nil {
		return err
	}
	*s = normalizeStringList(many...)
	return nil
}

func normalizeStringList(parts ...string) StringList {
	out := make(StringList, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// DNSConfig is the JSON config for dns checks.
type DNSConfig struct {
	Name       string     `json:"name"`
	RecordType string     `json:"record_type"`
	Expected   StringList `json:"expected"`
	Unexpected StringList `json:"unexpected"`
	Server     string     `json:"server"` // optional host:port of resolver
}

// DNSRunner resolves a DNS name and optionally matches expected / unexpected values.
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

	if len(cfg.Expected) > 0 {
		if !anyValueInList(values, cfg.Expected) {
			return Outcome{
				OK:        false,
				LatencyMs: latency,
				Message:   fmt.Sprintf("expected one of %v, got %v", []string(cfg.Expected), values),
			}
		}
	}

	if len(cfg.Unexpected) > 0 {
		if matched, hit := firstValueInList(values, cfg.Unexpected); hit {
			return Outcome{
				OK:        false,
				LatencyMs: latency,
				Message:   fmt.Sprintf("unexpected %s %q in %v", recordType, matched, values),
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

func valueMatches(got, want string) bool {
	return strings.EqualFold(got, want) || got == want
}

func anyValueInList(values []string, list StringList) bool {
	_, ok := firstValueInList(values, list)
	return ok
}

func firstValueInList(values []string, list StringList) (matched string, ok bool) {
	for _, v := range values {
		for _, want := range list {
			if valueMatches(v, want) {
				return v, true
			}
		}
	}
	return "", false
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
