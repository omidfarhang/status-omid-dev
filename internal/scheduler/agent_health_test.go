package scheduler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/alerts"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

func TestAgentHealthEpisodes(t *testing.T) {
	st, _ := setupOfflineTest(t)
	ctx := context.Background()
	agent, err := st.CreateAgent(ctx, store.CreateAgentInput{Name: "edge", ControlDirection: models.ControlDirectionAgentToMain})
	if err != nil {
		t.Fatal(err)
	}
	settings, err := st.UpdateAgentHealthSettings(ctx, agent.ID, models.AgentHealthSettings{DNSFailThreshold: 1, HTTPSFailThreshold: 2})
	if err != nil {
		t.Fatal(err)
	}
	var received []map[string]any
	inbox := make(chan map[string]any, 32)
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		inbox <- body
		w.WriteHeader(http.StatusNoContent)
	}))
	defer endpoint.Close()
	channel, err := st.CreateAlertChannel(ctx, store.CreateAlertChannelInput{
		Name: "private", Type: models.AlertChannelWebhook, Config: []byte(fmt.Sprintf(`{"url":%q}`, endpoint.URL)),
	})
	if err != nil {
		t.Fatal(err)
	}
	rule, err := st.CreateAlertRule(ctx, store.CreateAlertRuleInput{
		Name: "Edge health", Triggers: []string{models.TriggerAgentHealth}, AgentID: &agent.ID,
		ChannelIDs: []int64{channel.ID, channel.ID}, Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	sweep := func(at time.Time) {
		t.Helper()
		// Reconstruct the dispatcher to verify deduplication lives in the database.
		if err := sweepAgentHealth(ctx, &alerts.Dispatcher{Store: st}, nil, at); err != nil {
			t.Fatal(err)
		}
		for len(inbox) > 0 {
			received = append(received, <-inbox)
		}
	}
	failed, healthy := false, true
	report := func(sample *models.AgentHealthSample) {
		t.Helper()
		if sample != nil {
			sample.ConfigRevision = settings.Revision
		}
		if err := st.ApplyAgentReport(ctx, agent.ID, "test", nil, nil, sample); err != nil {
			t.Fatal(err)
		}
	}
	sweep(now)
	if len(received) != 0 {
		t.Fatal("never-connected agent sent an alert")
	}
	report(&models.AgentHealthSample{SampledAt: now, DNS: &failed, HTTPS: &healthy, Gateway: &healthy,
		Scope: "container", Disks: []models.AgentHealthDisk{{Path: "/data", Low: true}}})
	sweep(now)
	sweep(now.Add(OfflineGrace - time.Second))
	sweep(now.Add(OfflineGrace + time.Second))
	sweep(now.Add(3 * time.Minute))
	if len(received) != 3 {
		t.Fatalf("expected DNS, disk, and heartbeat failures, got %v", received)
	}

	// A heartbeat without fresh telemetry only recovers heartbeat.
	report(nil)
	sweep(now.Add(time.Second))
	if len(received) != 4 || received[3]["condition"] != "heartbeat" || received[3]["trigger"] != models.TriggerRecovery {
		t.Fatalf("expected heartbeat recovery only, got %v", received)
	}
	report(&models.AgentHealthSample{SampledAt: now.Add(time.Second), DNS: &healthy, HTTPS: &healthy,
		Scope: "container", Disks: []models.AgentHealthDisk{{Path: "/data"}}})
	// A late sample must not overwrite the newer observation.
	report(&models.AgentHealthSample{SampledAt: now, DNS: &failed})
	sweep(now.Add(2 * time.Second))
	sweep(now.Add(3 * time.Second))
	if len(received) != 6 {
		t.Fatalf("expected one recovery per condition, got %v", received)
	}
	failures := make(map[any]any)
	for _, event := range received {
		if _, hasCheck := event["check_id"]; hasCheck || event["kind"] != "agent_health" {
			t.Fatalf("expected a private agent event: %v", event)
		}
		condition, episode := event["condition"], event["episode"]
		if event["trigger"] == models.TriggerDown {
			failures[condition] = episode
		} else if episode != failures[condition] {
			t.Fatalf("recovery did not match its failure: %v", event)
		}
	}
	events, total, err := st.ListAlertEvents(ctx, store.ListAlertEventsFilter{})
	if err != nil || total != 6 {
		t.Fatalf("expected six delivery records: %v, %v", events, err)
	}
	for _, event := range events {
		if event.RuleID == nil || *event.RuleID != rule.ID || event.Status != "sent" {
			t.Fatalf("unexpected delivery record: %#v", event)
		}
	}
	sweep(now.Add(OfflineGrace + time.Second))
	if len(received) != 7 || received[6]["episode"] == failures["heartbeat"] {
		t.Fatalf("a new outage should open a separate episode: %v", received)
	}

	probe := func(offset time.Duration, result *bool) {
		t.Helper()
		at := now.Add(offset)
		report(&models.AgentHealthSample{SampledAt: at, HTTPS: result})
		sweep(at)
	}
	probe(4*time.Second, &failed)
	probe(4*time.Second, &failed)
	if len(received) != 8 || received[7]["condition"] != "heartbeat" {
		t.Fatalf("duplicate HTTPS sample should not alert; expected heartbeat recovery only: %v", received)
	}
	probe(5*time.Second, &healthy)
	probe(6*time.Second, &failed)
	probe(7*time.Second, nil)
	probe(8*time.Second, &failed)
	if len(received) != 8 {
		t.Fatalf("healthy and unavailable samples should reset the streak: %v", received)
	}
	probe(9*time.Second, &failed)
	sweep(now.Add(10 * time.Second))
	if len(received) != 9 || received[8]["condition"] != "https" || received[8]["trigger"] != models.TriggerDown {
		t.Fatalf("expected one HTTPS alert after two distinct failures: %v", received)
	}
	probe(11*time.Second, &healthy)
	if len(received) != 10 || received[9]["trigger"] != models.TriggerRecovery || received[9]["episode"] != received[8]["episode"] {
		t.Fatalf("expected a matching HTTPS recovery: %v", received)
	}
}
