package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

func TestMonitoring(t *testing.T) {
	handler, data := newTestServerWithStore(t)
	session := bootstrapAdmin(t, handler)
	ctx := context.Background()
	local, err := data.LocalAgentID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	remote, err := data.CreateAgent(ctx, store.CreateAgentInput{Name: "Edge", ControlDirection: models.ControlDirectionAgentToMain})
	if err != nil {
		t.Fatal(err)
	}
	check, err := data.CreateCheck(ctx, store.CreateCheckInput{Name: "API", Type: models.CheckTypeHTTP, Config: []byte(`{"url":"https://example.com"}`), IntervalSec: 60, TimeoutMs: 500, FailThreshold: 1, AgentIDs: []int64{local, remote.ID}})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	for _, probe := range []store.InsertResultInput{
		{ID: "old", CheckID: check.ID, AgentID: local, OK: true, LatencyMs: 80, CheckedAt: now.Add(-48 * time.Hour)},
		{ID: "ok", CheckID: check.ID, AgentID: local, OK: true, LatencyMs: 20, CheckedAt: now.Add(-5 * time.Minute)},
		{ID: "failed", CheckID: check.ID, AgentID: local, LatencyMs: 400, CheckedAt: now.Add(-time.Minute)},
	} {
		if _, err := data.InsertResult(ctx, probe); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := data.UpsertRuntime(ctx, check.ID, local, false, 400, "timeout", now, 1); err != nil {
		t.Fatal(err)
	}
	get := func(query string) []byte {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/monitoring?"+query, nil)
		addSession(req, session)
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", query, rec.Code, rec.Body.String())
		}
		return rec.Body.Bytes()
	}
	page := decodePage[store.MonitoringRow](t, get("check_id="+itoa(check.ID)+"&limit=1"))
	if page.Total != 2 || len(page.Items) != 1 {
		t.Fatalf("page: %+v", page)
	}
	row := page.Items[0]
	if row.AgentID != local || row.State != "down" || row.Uptime == nil || *row.Uptime != 50 || row.Average == nil || *row.Average != 20 || row.Latest == nil || *row.Latest != 400 {
		t.Fatalf("local: %+v", row)
	}
	page = decodePage[store.MonitoringRow](t, get("sort=uptime&direction=desc&limit=1&offset=1"))
	if len(page.Items) != 1 || page.Items[0].AgentID != remote.ID || page.Items[0].Uptime != nil || page.Items[0].State != "unknown" {
		t.Fatalf("remote: %+v", page)
	}
	page = decodePage[store.MonitoringRow](t, get("agent_id="+itoa(local)))
	if page.Total != 1 || page.Items[0].AgentID != local {
		t.Fatalf("filtered: %+v", page)
	}
	var history models.CheckStats
	if err := json.Unmarshal(get("history=1&check_id="+itoa(check.ID)+"&agent_id="+itoa(local)), &history); err != nil {
		t.Fatal(err)
	}
	if len(history.Latency) != 2 || len(history.History) != 24 {
		t.Fatalf("unexpected history: %+v", history)
	}
	for _, sample := range history.Latency {
		if sample.AgentID != local {
			t.Fatalf("unexpected location: %+v", sample)
		}
	}
	past := "check_id=" + itoa(check.ID) + "&agent_id=" + itoa(local) + "&timezone=UTC&end=" + now.Add(-36*time.Hour).Format(time.RFC3339)
	page = decodePage[store.MonitoringRow](t, get(past))
	if len(page.Items) != 1 {
		t.Fatalf("past page: %+v", page)
	}
	row = page.Items[0]
	if row.State != "up" || row.Latest == nil || *row.Latest != 80 || row.Uptime == nil || *row.Uptime != 100 || row.Average == nil || *row.Average != 80 {
		t.Fatalf("past readings: %+v", row)
	}
	if err := json.Unmarshal(get(past+"&history=1"), &history); err != nil {
		t.Fatal(err)
	}
	if len(history.Latency) != 1 || history.Latency[0].LatencyMs != 80 {
		t.Fatalf("past history: %+v", history)
	}
}
