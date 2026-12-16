package probes_test

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/probes"
)

func TestHTTPRunnerOK(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(srv.Close)

	cfg, _ := json.Marshal(probes.HTTPConfig{
		URL:            srv.URL,
		Method:         "GET",
		ExpectedStatus: 200,
		BodyContains:   `"ok":true`,
	})
	out := probes.Run(context.Background(), "http", string(cfg), 2000, 0)
	if !out.OK {
		t.Fatalf("expected ok, got %#v", out)
	}
}

func TestHTTPRunnerJSONPath(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","items":[{"n":1}]}`))
	}))
	t.Cleanup(srv.Close)

	cfg, _ := json.Marshal(probes.HTTPConfig{
		URL:          srv.URL,
		JSONPath:     "$.status",
		JSONExpected: "ok",
	})
	out := probes.Run(context.Background(), "http", string(cfg), 2000, 0)
	if !out.OK {
		t.Fatalf("expected ok, got %#v", out)
	}

	cfgBad, _ := json.Marshal(probes.HTTPConfig{
		URL:          srv.URL,
		JSONPath:     "$.items[0].n",
		JSONExpected: "9",
	})
	out = probes.Run(context.Background(), "http", string(cfgBad), 2000, 0)
	if out.OK {
		t.Fatalf("expected json_path mismatch failure, got %#v", out)
	}
}

func TestEvalJSONPath(t *testing.T) {
	var doc any
	if err := json.Unmarshal([]byte(`{"a":{"b":[10,{"c":"x"}]}}`), &doc); err != nil {
		t.Fatal(err)
	}
	v, err := probes.EvalJSONPath(doc, "$.a.b[1].c")
	if err != nil {
		t.Fatal(err)
	}
	if v != "x" {
		t.Fatalf("got %#v", v)
	}
	_, err = probes.EvalJSONPath(doc, "missing")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestHTTPRunnerBadStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)

	cfg, _ := json.Marshal(probes.HTTPConfig{URL: srv.URL, ExpectedStatus: 200})
	out := probes.Run(context.Background(), "http", string(cfg), 2000, 0)
	if out.OK {
		t.Fatalf("expected failure, got %#v", out)
	}
}

func TestTCPRunner(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()

	_, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatal(err)
	}

	cfg, _ := json.Marshal(probes.TCPConfig{Host: "127.0.0.1", Port: port})
	out := probes.Run(context.Background(), "tcp", string(cfg), 2000, 0)
	if !out.OK {
		t.Fatalf("expected ok, got %#v", out)
	}

	// Closed port should fail.
	_ = ln.Close()
	time.Sleep(20 * time.Millisecond)
	out = probes.Run(context.Background(), "tcp", string(cfg), 200, 0)
	if out.OK {
		t.Fatalf("expected failure after close, got %#v", out)
	}
}

func TestDNSRunnerLocalhost(t *testing.T) {
	cfg, _ := json.Marshal(probes.DNSConfig{Name: "localhost", RecordType: "A"})
	out := probes.Run(context.Background(), "dns", string(cfg), 3000, 0)
	if !out.OK {
		t.Fatalf("expected ok resolving localhost, got %#v", out)
	}
}

func TestDNSRunnerExpectedMismatch(t *testing.T) {
	cfg, _ := json.Marshal(probes.DNSConfig{
		Name:       "localhost",
		RecordType: "A",
		Expected:   probes.StringList{"203.0.113.1"},
	})
	out := probes.Run(context.Background(), "dns", string(cfg), 3000, 0)
	if out.OK {
		t.Fatalf("expected mismatch failure, got %#v", out)
	}
}

func TestDNSRunnerExpectedMultiAllow(t *testing.T) {
	cfg, _ := json.Marshal(probes.DNSConfig{
		Name:       "localhost",
		RecordType: "A",
		Expected:   probes.StringList{"203.0.113.1", "127.0.0.1"},
	})
	out := probes.Run(context.Background(), "dns", string(cfg), 3000, 0)
	if !out.OK {
		t.Fatalf("expected ok with multi allowlist, got %#v", out)
	}
}

func TestDNSRunnerUnexpectedHit(t *testing.T) {
	cfg, _ := json.Marshal(probes.DNSConfig{
		Name:       "localhost",
		RecordType: "A",
		Unexpected: probes.StringList{"127.0.0.1", "::1"},
	})
	out := probes.Run(context.Background(), "dns", string(cfg), 3000, 0)
	if out.OK {
		t.Fatalf("expected unexpected-value failure, got %#v", out)
	}
	if !strings.Contains(out.Message, "unexpected") {
		t.Fatalf("expected unexpected message, got %#v", out)
	}
}

func TestDNSRunnerUnexpectedMiss(t *testing.T) {
	cfg, _ := json.Marshal(probes.DNSConfig{
		Name:       "localhost",
		RecordType: "A",
		Unexpected: probes.StringList{"203.0.113.1"},
	})
	out := probes.Run(context.Background(), "dns", string(cfg), 3000, 0)
	if !out.OK {
		t.Fatalf("expected ok when unexpected list misses, got %#v", out)
	}
}

func TestDNSRunnerStringListJSONDecode(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		raw  string
		want bool
	}{
		{
			name: "expected string legacy",
			raw:  `{"name":"localhost","record_type":"A","expected":"203.0.113.1"}`,
			want: false,
		},
		{
			name: "expected array allow",
			raw:  `{"name":"localhost","record_type":"A","expected":["203.0.113.1","127.0.0.1"]}`,
			want: true,
		},
		{
			name: "unexpected string hit",
			raw:  `{"name":"localhost","record_type":"A","unexpected":"127.0.0.1"}`,
			want: false,
		},
		{
			name: "unexpected array miss",
			raw:  `{"name":"localhost","record_type":"A","unexpected":["203.0.113.1","198.51.100.1"]}`,
			want: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := probes.Run(context.Background(), "dns", tc.raw, 3000, 0)
			if out.OK != tc.want {
				t.Fatalf("OK=%v want %v; out=%#v", out.OK, tc.want, out)
			}
		})
	}
}

func TestSSLRunner(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	host, portStr, err := net.SplitHostPort(srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatal(err)
	}

	cfg, _ := json.Marshal(probes.SSLConfig{
		Host:     host,
		Port:     port,
		WarnDays: 36500,
		CritDays: 0,
	})
	out := probes.Run(context.Background(), "ssl", string(cfg), 3000, 0)
	if !strings.Contains(out.Message, "ssl_") {
		t.Fatalf("expected ssl_* message, got %#v", out)
	}

	// Crit threshold far above remaining lifetime → failure.
	cfgCrit, _ := json.Marshal(probes.SSLConfig{
		Host:     host,
		Port:     port,
		WarnDays: 365000,
		CritDays: 364999,
	})
	out = probes.Run(context.Background(), "ssl", string(cfgCrit), 3000, 0)
	if out.OK {
		t.Fatalf("expected ssl_crit failure, got %#v", out)
	}
	if !strings.Contains(out.Message, "ssl_crit") {
		t.Fatalf("expected ssl_crit message, got %s", out.Message)
	}
}

func TestICMPRunnerLocalhost(t *testing.T) {
	for _, host := range []string{"127.0.0.1", "::1"} {
		t.Run(host, func(t *testing.T) { testICMPLoopback(t, host) })
	}
}

func testICMPLoopback(t *testing.T, host string) {
	t.Helper()
	cfg, _ := json.Marshal(probes.ICMPConfig{Host: host, Count: 1})
	out := probes.Run(context.Background(), "icmp", string(cfg), 2000, 0)
	if out.OK {
		return
	}
	// Permission failures are acceptable in restricted CI/sandbox environments.
	if strings.Contains(out.Message, "CAP_NET_RAW") || strings.Contains(out.Message, "permission") ||
		strings.Contains(out.Message, "not permitted") || strings.Contains(out.Message, "no ICMP reply") ||
		(host == "::1" && (strings.Contains(out.Message, "address family not supported") ||
			strings.Contains(out.Message, "cannot assign requested address"))) {
		t.Logf("icmp not available in this environment: %s", out.Message)
		return
	}
	t.Fatalf("unexpected icmp failure: %#v", out)
}

func TestParseAndEnrichReachability(t *testing.T) {
	parsed, err := probes.ParseProbeAddress("10.0.0.5:8443")
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Host != "10.0.0.5" || parsed.Port != 8443 {
		t.Fatalf("parsed = %#v", parsed)
	}

	cfg, _ := json.Marshal(probes.AgentReachabilityConfig{
		TargetAgentID: 2,
		Method:        "tcp",
		Port:          8443,
	})
	enriched, err := probes.EnrichReachabilityConfig(string(cfg), "10.0.0.5:9000")
	if err != nil {
		t.Fatal(err)
	}
	var got probes.AgentReachabilityConfig
	if err := json.Unmarshal([]byte(enriched), &got); err != nil {
		t.Fatal(err)
	}
	if got.ResolvedHost != "10.0.0.5" || got.ResolvedPort != 9000 {
		t.Fatalf("enriched = %#v", got)
	}

	out := probes.Run(context.Background(), "agent_reachability", enriched, 200, 0)
	// Nothing listening — expect failure, but config must be accepted.
	if out.OK {
		t.Fatalf("expected tcp reachability failure, got %#v", out)
	}
	if !strings.Contains(out.Message, "agent_reachability") {
		t.Fatalf("expected prefixed message, got %s", out.Message)
	}
}

func TestAgentReachabilityHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	cfg, _ := json.Marshal(probes.AgentReachabilityConfig{
		TargetAgentID:  1,
		Method:         "http",
		HTTPPath:       "/health",
		ExpectedStatus: 200,
	})
	enriched, err := probes.EnrichReachabilityConfig(string(cfg), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	out := probes.Run(context.Background(), "agent_reachability", enriched, 2000, 0)
	if !out.OK {
		t.Fatalf("expected ok, got %#v", out)
	}
}
