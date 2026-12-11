package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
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
