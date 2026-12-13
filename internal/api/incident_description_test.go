package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

func TestIncidentDescriptionInPublicHistory(t *testing.T) {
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
	if _, err := st.UpdateStatusPageConfig(ctx, models.StatusPageConfig{
		Title: "Status", Settings: models.DefaultStatusPageSettings(), CheckIDs: []int64{check.ID},
	}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	incident, err := st.OpenIncident(ctx, check.ID, "Probe failed", now.Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/incidents/" + itoa(incident.ID) + "/description"
	save := func(body string) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPut, path, strings.NewReader(body))
		addSession(req, cookie)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("save description: %d %s", rec.Code, rec.Body)
		}
	}
	readHistory := func(query string) store.PublicHistory {
		t.Helper()
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/public/history?"+query, nil))
		var history store.PublicHistory
		if rec.Code != http.StatusOK {
			t.Fatalf("read public history: %d %s", rec.Code, rec.Body)
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &history); err != nil {
			t.Fatal(err)
		}
		return history
	}

	save(`{"description":"  Network maintenance\nService was briefly unavailable.  "}`)
	want := "Network maintenance\nService was briefly unavailable."
	publicLink := "/api/public/incident/" + itoa(incident.ID)
	readIncident := func(path string, wantStatus int) store.PublicIncidentPage {
		t.Helper()
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != wantStatus {
			t.Fatalf("read public incident: %d %s", rec.Code, rec.Body)
		}
		var page store.PublicIncidentPage
		if wantStatus == http.StatusOK {
			if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
				t.Fatal(err)
			}
		}
		return page
	}
	if _, err := st.CreateStatusPage(ctx, store.StatusPageWriteInput{
		Slug: "other", Title: "Other", Settings: models.DefaultStatusPageSettings(),
	}); err != nil {
		t.Fatal(err)
	}
	readIncident(publicLink+"?slug=other", http.StatusNotFound)
	if page := readIncident(publicLink, http.StatusOK); page.Incident.Status != models.IncidentOpen || page.Incident.Description != want {
		t.Fatalf("expected open incident and public description, got %+v", page)
	}
	active := readHistory("preview=true").ActiveIncidents
	if len(active) != 1 || active[0].Description != want || active[0].Summary != "Probe failed" || len(active[0].Updates) != 1 {
		t.Fatalf("expected description alongside the original active incident, got %+v", active)
	}

	if _, err := st.ResolveOpenIncident(ctx, check.ID, now); err != nil {
		t.Fatal(err)
	}
	if page := readIncident(publicLink, http.StatusOK); page.Incident.Status != models.IncidentResolved || len(page.Incident.Updates) != 2 {
		t.Fatalf("expected the same link to show resolution, got %+v", page)
	}
	query := "date=" + now.Format(time.DateOnly)
	days := readHistory(query).Days
	if len(days) != 1 || len(days[0].Events) != 1 || days[0].Events[0].Incident == nil || days[0].Events[0].Incident.Description != want {
		t.Fatalf("expected description on the resolved incident, got %+v", days)
	}

	save(`{"description":""}`)
	days = readHistory(query).Days
	if len(days) != 1 || len(days[0].Events) != 1 || days[0].Events[0].Incident == nil || days[0].Events[0].Incident.Description != "" || len(days[0].Events[0].Incident.Updates) != 2 {
		t.Fatalf("expected cleared description and intact timeline, got %+v", days)
	}
}
