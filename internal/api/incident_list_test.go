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

func TestIncidentListFilters(t *testing.T) {
	handler, st := newTestServerWithStore(t)
	cookie := bootstrapAdmin(t, handler)
	ctx := context.Background()
	agentID, err := st.LocalAgentID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	check, err := st.CreateCheck(ctx, store.CreateCheckInput{
		Name: "API", Type: models.CheckTypeTCP, Config: []byte(`{"host":"127.0.0.1","port":80}`),
		IntervalSec: 60, TimeoutMs: 500, FailThreshold: 1, AgentIDs: []int64{agentID},
	})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	active, err := st.OpenIncident(ctx, check.ID, "down", start.Add(time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.InsertResult(ctx, store.InsertResultInput{
		ID: "failure", CheckID: check.ID, AgentID: agentID, CheckedAt: start.Add(time.Minute), OK: false,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateIncidentUpdate(ctx, active.ID, "monitoring", "Watching"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.ExecContext(ctx, `INSERT INTO incidents (check_id, status, opened_at, resolved_at, severity, peak_severity)
		VALUES (?, 'resolved', '2025-01-01T20:00:00Z', '2025-01-01T21:00:00Z', 'minor', 'major'),
		(?, 'resolved', '2025-01-02T00:00:00.001Z', '2025-01-02T01:00:00Z', 'minor', 'minor')`, check.ID, check.ID); err != nil {
		t.Fatal(err)
	}
	list := func(query string, code int) models.Page[models.Incident] {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/incidents?"+query, nil)
		addSession(req, cookie)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != code {
			t.Fatalf("%s: %d %s", query, rec.Code, rec.Body)
		}
		var page models.Page[models.Incident]
		if code == http.StatusOK {
			if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
				t.Fatal(err)
			}
		}
		return page
	}
	rangeQuery := "from=2025-01-01&through=2025-01-01&severity=major&open_first=true&latest_update=true"
	page := list(rangeQuery+"&limit=1", http.StatusOK)
	if page.Total != 2 || len(page.Items) != 1 || page.Items[0].ID != active.ID || page.Items[0].LatestUpdate == nil || page.Items[0].LatestUpdate.Message != "Watching" {
		t.Fatalf("unexpected first page: %+v", page)
	}
	page = list(rangeQuery+"&offset=1&limit=1", http.StatusOK)
	if len(page.Items) != 1 || page.Items[0].Status != models.IncidentResolved {
		t.Fatalf("unexpected second page: %+v", page)
	}
	agentQuery := "agent_id=" + itoa(agentID)
	for mode, expected := range map[string]int{"": 3, "&agent_match=assigned": 3, "&agent_match=reported": 1} {
		if got := list(agentQuery+mode, http.StatusOK).Total; got != expected {
			t.Errorf("%s: got %d, want %d", mode, got, expected)
		}
	}
	for _, query := range []string{"severity=unknown", "agent_match=reported", agentQuery + "&agent_match=unknown", "from=2025-01-02&through=2025-01-01", "through=invalid", "from=2025-01-01&interval=day"} {
		list(query, http.StatusBadRequest)
	}
}
