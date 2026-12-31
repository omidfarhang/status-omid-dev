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
	if row.Failures != 1 || row.Peak != 20 {
		t.Fatalf("failure count and successful peak: %+v", row)
	}
	selection := "check_id=999999&check_id=" + itoa(check.ID) + "&agent_id=" + itoa(local) + "&agent_id=" + itoa(remote.ID)
	page = decodePage[store.MonitoringRow](t, get(selection))
	if page.Total != 2 || page.Items[1].Peak != 20 {
		t.Fatalf("multiple selections and shared scale: %+v", page)
	}
	for _, state := range []string{"offline", "no_samples"} {
		page = decodePage[store.MonitoringRow](t, get(selection+"&state="+state))
		if page.Total != 1 || page.Items[0].AgentID != remote.ID {
			t.Fatalf("%s: %+v", state, page)
		}
	}
	if row.AgentID != local || row.State != "down" || row.Uptime == nil || *row.Uptime != 50 || row.Average == nil || *row.Average != 20 || row.Latest == nil || *row.Latest != 400 {
		t.Fatalf("local: %+v", row)
	}
	page = decodePage[store.MonitoringRow](t, get("sort=uptime&direction=desc&limit=1&offset=1"))
	if len(page.Items) != 1 || page.Items[0].AgentID != remote.ID || page.Items[0].Uptime != nil || page.Items[0].State != "offline" || page.Items[0].LastProbe != nil {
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
	if row.LastProbe == nil || !row.LastProbe.Equal(now.Add(-48*time.Hour)) {
		t.Fatalf("historical last probe: %+v", row)
	}
	start := now.Add(-5 * time.Minute).Format(time.RFC3339Nano)
	finish := now.Add(-time.Minute).Format(time.RFC3339Nano)
	custom := "check_id=" + itoa(check.ID) + "&agent_id=" + itoa(local) + "&window=custom&from=" + start + "&to=" + finish
	page = decodePage[store.MonitoringRow](t, get(custom))
	if len(page.Items) != 1 || page.Items[0].State != "up" || page.Items[0].Uptime == nil || *page.Items[0].Uptime != 100 {
		t.Fatalf("custom range should include the success and exclude the failure: %+v", page)
	}
	if err := json.Unmarshal(get(custom+"&history=1"), &history); err != nil {
		t.Fatal(err)
	}
	if len(history.Latency) != 1 || history.Latency[0].LatencyMs != 20 || !history.RangeStart.Equal(now.Add(-5*time.Minute)) || !history.RangeEnd.Equal(now.Add(-time.Minute)) {
		t.Fatalf("custom history: %+v", history)
	}
	for _, invalid := range []string{"from=" + start, "from=" + finish + "&to=" + start, "window=custom", "from=" + start + "&to=bad", "agent_id=1&agent_id=bad", "state=bad", "history=1&" + selection} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/monitoring?"+invalid, nil)
		addSession(req, session)
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("invalid range %s: %d", invalid, rec.Code)
		}
	}
	if err := data.TouchAgentHeartbeat(ctx, remote.ID, "test"); err != nil {
		t.Fatal(err)
	}
	page = decodePage[store.MonitoringRow](t, get("agent_id="+itoa(remote.ID)))
	if len(page.Items) != 1 || page.Items[0].State != "no_samples" {
		t.Fatalf("online without probes: %+v", page)
	}
	if _, _, err := data.UpsertRuntime(ctx, check.ID, local, true, 19, "ok", now, 1); err != nil {
		t.Fatal(err)
	}
	page = decodePage[store.MonitoringRow](t, get("problems=1&limit=1"))
	if page.Total != 1 || len(page.Items) != 1 || page.Items[0].State != "up" || page.Items[0].LastProbe == nil || !page.Items[0].LastProbe.Equal(now) {
		t.Fatalf("recovered failure: %+v", page)
	}
	page = decodePage[store.MonitoringRow](t, get(past+"&problems=1"))
	if page.Total != 0 {
		t.Fatalf("failure outside window: %+v", page)
	}
	if _, _, err := data.UpsertRuntime(ctx, check.ID, remote.ID, true, 34, "ssl_warn: expiring", now, 1); err != nil {
		t.Fatal(err)
	}
	page = decodePage[store.MonitoringRow](t, get("problems=1&limit=1"))
	if page.Total != 2 || len(page.Items) != 1 || page.Items[0].State != "warn" {
		t.Fatalf("warning and recovered failure: %+v", page)
	}
}
