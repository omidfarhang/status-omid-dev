package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

func TestAgentHealthInventoryAndHistory(t *testing.T) {
	router, dataStore, _ := newAgentProtocolServer(t)
	ctx := context.Background()
	agent, err := dataStore.CreateAgent(ctx, store.CreateAgentInput{Name: "edge", ControlDirection: models.ControlDirectionAgentToMain})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(30 * time.Second)
	for _, sample := range []struct {
		at  time.Time
		cpu float64
	}{
		{now.Add(-30 * time.Second), 12}, {now, 17}, {now, 99}, {now.Add(time.Second), 25},
	} {
		if err := dataStore.ApplyAgentReport(ctx, agent.ID, "", nil, nil, &models.AgentHealthSample{
			SampledAt: sample.at, Scope: "host", CPUPercent: &sample.cpu,
		}); err != nil {
			t.Fatal(err)
		}
	}
	detailURL := fmt.Sprintf("/api/agents/%d?health=1", agent.ID)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, detailURL, nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated detail: %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/setup",
		strings.NewReader(`{"username":"admin","password":"health-test-password1"}`)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup: %d %s", rec.Code, rec.Body)
	}
	session := firstCookie(rec, "status_session")
	get := func(url string, output any) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, url, nil)
		addSession(req, session)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s: %d %s", url, rec.Code, rec.Body)
		}
		if err := json.Unmarshal(rec.Body.Bytes(), output); err != nil {
			t.Fatal(err)
		}
	}
	var expected models.Agent
	get(detailURL, &expected)
	if expected.Health == nil || expected.Health.CPUPercent == nil || *expected.Health.CPUPercent != 25 ||
		expected.HealthStale || len(expected.HealthHistory) != 2 || *expected.HealthHistory[0].CPUPercent != 12 ||
		*expected.HealthHistory[1].CPUPercent != 25 {
		t.Fatalf("unexpected detail: %+v", expected)
	}
	failed, passed, gatewayLatency := false, true, 0
	hostResolvers := []string{"8.8.8.8", "1.1.1.1", "217.218.127.127", "217.218.155.155"}
	if err := dataStore.ApplyAgentReport(ctx, agent.ID, "", nil, nil, &models.AgentHealthSample{
		SampledAt: now.Add(2 * time.Second), HTTPS: &failed, HTTPSFailure: models.AgentProbeHTTPStatus, HTTPSStatus: 503,
		Gateway: &passed, GatewayLatencyMs: &gatewayLatency,
		DNSResolvers: []string{"127.0.0.11"}, DNSUpstreams: []string{"127.0.0.53"}, HostDNSResolvers: hostResolvers,
	}); err != nil {
		t.Fatal(err)
	}
	var delta models.Agent
	get(fmt.Sprintf("%s&health_since=%d", detailURL, now.Add(1500*time.Millisecond).UnixMilli()), &delta)
	if len(delta.HealthHistory) != 1 || delta.HealthHistory[0].HTTPSFailure != models.AgentProbeHTTPStatus ||
		delta.HealthHistory[0].HTTPSStatus != 503 || delta.HealthHistory[0].CPUPercent != nil ||
		delta.HealthHistory[0].GatewayLatencyMs == nil || *delta.HealthHistory[0].GatewayLatencyMs != 0 {
		t.Fatalf("expected the connectivity-only failure in history: %+v", delta.HealthHistory)
	}
	if delta.Health == nil || !slices.Equal(delta.Health.DNSResolvers, []string{"127.0.0.11"}) ||
		!slices.Equal(delta.Health.DNSUpstreams, []string{"127.0.0.53"}) ||
		!slices.Equal(delta.Health.HostDNSResolvers, hostResolvers) {
		t.Fatalf("expected all three resolver lists in the latest sample: %+v", delta.Health)
	}
	var inventory struct{ Items []models.Agent }
	get("/api/agents?health=1&limit=50", &inventory)
	for _, item := range inventory.Items {
		if item.ID == agent.ID {
			if item.Health == nil || len(item.HealthHistory) != 0 {
				t.Fatalf("inventory should include only the latest sample: %+v", item)
			}
			return
		}
	}
	t.Fatal("agent missing from inventory")
}

func TestAgentHealthSettingsSync(t *testing.T) {
	router, dataStore, _ := newAgentProtocolServer(t)
	ctx := context.Background()
	agent, err := dataStore.CreateAgent(ctx, store.CreateAgentInput{Name: "edge", ControlDirection: models.ControlDirectionAgentToMain})
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/setup",
		strings.NewReader(`{"username":"admin","password":"health-test-password1"}`)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup: %d", rec.Code)
	}
	session := firstCookie(rec, "status_session")
	req := httptest.NewRequest(http.MethodPut, fmt.Sprintf("/api/agents/%d/health-settings", agent.ID),
		strings.NewReader(`{"scope":"container","filesystems":["/data/"],"dns_name":"example.test","dns_resolver":"192.0.2.53","gateway":"fe80::1%eth0"}`))
	addSession(req, session)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("save: %d %s", rec.Code, rec.Body)
	}
	var settings models.AgentHealthSettings
	if err := json.Unmarshal(rec.Body.Bytes(), &settings); err != nil || settings.Revision == "" {
		t.Fatalf("settings: %#v, %v", settings, err)
	}
	dataStore.PublicURL = "https://main.example.test"
	req = httptest.NewRequest(http.MethodGet, "/agent/config", nil)
	req.Header.Set("Authorization", "Bearer "+agent.Token)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	var snapshot store.AgentConfigSnapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &snapshot); err != nil || rec.Code != http.StatusOK ||
		snapshot.ConfigVersion <= agent.ConfigVersion || snapshot.HealthConfig == nil ||
		snapshot.HealthConfig.Revision != settings.Revision || len(snapshot.HealthConfig.Filesystems) != 1 ||
		snapshot.HealthConfig.Filesystems[0] != "/data" || snapshot.HealthConfig.DNSResolver != "192.0.2.53" ||
		snapshot.HealthConfig.Gateway != "fe80::1%eth0" || snapshot.HealthConfig.DefaultHTTPSURL != dataStore.PublicURL {
		t.Fatalf("snapshot: %s, %v", rec.Body, err)
	}
	healthy := true
	now := time.Now().UTC()
	for _, report := range []models.AgentHealthSample{
		{SampledAt: now, ConfigRevision: settings.Revision, DNS: &healthy},
		{SampledAt: now.Add(time.Second), ConfigRevision: "old-config"},
	} {
		payload, err := json.Marshal(map[string]any{"health": report})
		if err != nil {
			t.Fatal(err)
		}
		req = httptest.NewRequest(http.MethodPost, "/agent/heartbeat", strings.NewReader(string(payload)))
		req.Header.Set("Authorization", "Bearer "+agent.Token)
		rec = httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("heartbeat: %d %s", rec.Code, rec.Body)
		}
	}
	assertAgentDNSHealthy(t, ctx, dataStore, agent.ID)
}
