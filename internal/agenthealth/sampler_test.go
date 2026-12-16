package agenthealth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
)

func TestConnectivitySignalsAreIndependent(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ready" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		http.Redirect(w, r, "/ready", http.StatusFound)
	}))
	defer server.Close()
	sampler, err := FromEnv(func(key string) string {
		switch key {
		case "STATUS_HEALTH_DNS_NAME":
			return "localhost"
		case "STATUS_HEALTH_HTTPS_URL":
			return server.URL + "/ready"
		default:
			return ""
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	sampler.client.Transport = server.Client().Transport
	var memory, cpu sustained
	var usage cpuUsageTracker
	sample := sampler.sample(context.Background(), time.Now(), &memory, &cpu, &usage)
	if sample.DNS == nil || !*sample.DNS || sample.HTTPS == nil || !*sample.HTTPS || sample.Gateway != nil {
		t.Fatalf("unexpected initial health sample: %#v", sample)
	}
	if sample.DNSLatencyMs == nil || *sample.DNSLatencyMs < 0 ||
		sample.HTTPSLatencyMs == nil || *sample.HTTPSLatencyMs < 0 || sample.GatewayLatencyMs != nil {
		t.Fatalf("expected latency only for completed DNS and HTTPS probes: %#v", sample)
	}
	sampler.endpoint = server.URL + "/redirect"
	sample = sampler.sample(context.Background(), time.Now(), &memory, &cpu, &usage)
	if sample.DNS == nil || !*sample.DNS || sample.HTTPS == nil || *sample.HTTPS ||
		sample.HTTPSFailure != models.AgentProbeHTTPStatus || sample.HTTPSStatus != http.StatusFound ||
		sample.HTTPSLatencyMs != nil {
		t.Fatalf("expected healthy DNS and failed HTTPS, got %#v", sample)
	}
}

func TestSustainedPressure(t *testing.T) {
	average, valid := parsePressure("some avg10=50.00 avg60=21.50 avg300=3.12 total=1234\nfull avg60=0.00")
	if !valid || average != 21.5 {
		t.Fatalf("pressure read = %f, %t", average, valid)
	}
	var tracker sustained
	now := time.Now()
	for index := 0; index < sustainedSamples-1; index++ {
		if result := tracker.observe(now, true, true); result != nil {
			t.Fatal("pressure fired before the sustained window elapsed")
		}
		now = now.Add(interval)
	}
	if result := tracker.observe(now, true, false); result != nil {
		t.Fatal("missing pressure data must stay unknown")
	}
	for index := 0; index < sustainedSamples-1; index++ {
		now = now.Add(interval)
		if result := tracker.observe(now, true, true); result != nil {
			t.Fatal("missing data must reset the sustained window")
		}
	}
	now = now.Add(interval)
	if result := tracker.observe(now, true, true); result == nil || !*result {
		t.Fatal("expected to report sustained pressure")
	}
	if result := tracker.observe(now.Add(interval), false, true); result == nil || *result {
		t.Fatal("expected pressure recovery")
	}
}
