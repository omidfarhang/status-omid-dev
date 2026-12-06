package store_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/auth"
	"github.com/omidfarhang/status-omid-dev/internal/db"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

func TestListAgentsIncludesAssignedCheckIDs(t *testing.T) {
	sqlDB, err := db.Open("sqlite://" + filepath.Join(t.TempDir(), "agents-assign.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	ctx := context.Background()
	if err := auth.EnsureLocalAgent(ctx, sqlDB); err != nil {
		t.Fatal(err)
	}
	st := &store.Store{DB: sqlDB}

	localID, err := st.LocalAgentID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	remote, err := st.CreateAgent(ctx, store.CreateAgentInput{
		Name:             "edge-list",
		ControlDirection: models.ControlDirectionAgentToMain,
	})
	if err != nil {
		t.Fatal(err)
	}

	cfg, _ := json.Marshal(map[string]any{"url": "http://127.0.0.1:9", "expected_status": 200})
	c1, err := st.CreateCheck(ctx, store.CreateCheckInput{
		Name: "Alpha", Type: models.CheckTypeHTTP, Config: cfg,
		IntervalSec: 60, TimeoutMs: 500, FailThreshold: 1, AgentIDs: []int64{localID, remote.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	c2, err := st.CreateCheck(ctx, store.CreateCheckInput{
		Name: "Beta", Type: models.CheckTypeHTTP, Config: cfg,
		IntervalSec: 60, TimeoutMs: 500, FailThreshold: 1, AgentIDs: []int64{localID},
	})
	if err != nil {
		t.Fatal(err)
	}

	list, _, err := st.ListAgents(ctx, store.ListAgentsFilter{})
	if err != nil {
		t.Fatal(err)
	}
	byID := map[int64]models.Agent{}
	for _, a := range list {
		byID[a.ID] = a
	}
	local := byID[localID]
	if len(local.AssignedCheckIDs) != 2 {
		t.Fatalf("local assigned=%v want 2 (c1=%d c2=%d)", local.AssignedCheckIDs, c1.ID, c2.ID)
	}
	remoteAgent := byID[remote.ID]
	if len(remoteAgent.AssignedCheckIDs) != 1 || remoteAgent.AssignedCheckIDs[0] != c1.ID {
		t.Fatalf("remote assigned=%v want [%d]", remoteAgent.AssignedCheckIDs, c1.ID)
	}
}

func TestBatchedListChecksAgentsAndConfirmingAgents(t *testing.T) {
	sqlDB, err := db.Open("sqlite://" + filepath.Join(t.TempDir(), "hot.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	ctx := context.Background()
	if err := auth.EnsureLocalAgent(ctx, sqlDB); err != nil {
		t.Fatal(err)
	}
	st := &store.Store{DB: sqlDB}

	localID, err := st.LocalAgentID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	remote, err := st.CreateAgent(ctx, store.CreateAgentInput{Name: "edge-a", ControlDirection: models.ControlDirectionAgentToMain})
	if err != nil {
		t.Fatal(err)
	}

	cfg, _ := json.Marshal(map[string]any{"url": "http://127.0.0.1:9", "expected_status": 200})
	c1, err := st.CreateCheck(ctx, store.CreateCheckInput{
		Name: "Alpha", Type: models.CheckTypeHTTP, Config: cfg,
		IntervalSec: 60, TimeoutMs: 500, FailThreshold: 1, AgentIDs: []int64{localID, remote.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	c2, err := st.CreateCheck(ctx, store.CreateCheckInput{
		Name: "Beta", Type: models.CheckTypeHTTP, Config: cfg,
		IntervalSec: 60, TimeoutMs: 500, FailThreshold: 1, AgentIDs: []int64{remote.ID},
	})
	if err != nil {
		t.Fatal(err)
	}

	list, _, err := st.ListChecks(ctx, store.ListChecksFilter{})
	if err != nil {
		t.Fatal(err)
	}
	byID := map[int64]models.Check{}
	for _, c := range list {
		byID[c.ID] = c
	}
	if len(byID[c1.ID].AgentIDs) != 2 {
		t.Fatalf("c1 agents=%v", byID[c1.ID].AgentIDs)
	}
	if len(byID[c2.ID].AgentIDs) != 1 || byID[c2.ID].AgentIDs[0] != remote.ID {
		t.Fatalf("c2 agents=%v", byID[c2.ID].AgentIDs)
	}

	now := time.Now().UTC()
	inc1, err := st.OpenIncident(ctx, c1.ID, "down", now.Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	inc2, err := st.OpenIncident(ctx, c2.ID, "down", now.Add(-30*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.InsertResult(ctx, store.InsertResultInput{
		ID: "fail-local", CheckID: c1.ID, AgentID: localID, OK: false, Message: "fail", CheckedAt: now.Add(-20 * time.Second),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.InsertResult(ctx, store.InsertResultInput{
		ID: "fail-remote-1", CheckID: c1.ID, AgentID: remote.ID, OK: false, Message: "fail", CheckedAt: now.Add(-10 * time.Second),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.InsertResult(ctx, store.InsertResultInput{
		ID: "fail-remote-2", CheckID: c2.ID, AgentID: remote.ID, OK: false, Message: "fail", CheckedAt: now.Add(-5 * time.Second),
	}); err != nil {
		t.Fatal(err)
	}

	incs, _, err := st.ListIncidents(ctx, store.ListIncidentsFilter{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	incByID := map[int64]models.Incident{}
	for _, inc := range incs {
		incByID[inc.ID] = inc
	}
	if got := incByID[inc1.ID].ConfirmingAgents; len(got) != 2 {
		t.Fatalf("inc1 confirming=%v", got)
	}
	if got := incByID[inc2.ID].ConfirmingAgents; len(got) != 1 || got[0] != "edge-a" {
		t.Fatalf("inc2 confirming=%v", got)
	}
}

func TestPublicStatusMaintenanceAndLocationsBatched(t *testing.T) {
	sqlDB, err := db.Open("sqlite://" + filepath.Join(t.TempDir(), "pub.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	ctx := context.Background()
	if err := auth.EnsureLocalAgent(ctx, sqlDB); err != nil {
		t.Fatal(err)
	}
	st := &store.Store{DB: sqlDB}

	localID, err := st.LocalAgentID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	remote, err := st.CreateAgent(ctx, store.CreateAgentInput{Name: "edge-b", ControlDirection: models.ControlDirectionAgentToMain})
	if err != nil {
		t.Fatal(err)
	}

	cfg, _ := json.Marshal(map[string]any{"url": "http://127.0.0.1:9", "expected_status": 200})
	c1, err := st.CreateCheck(ctx, store.CreateCheckInput{
		Name: "API", Type: models.CheckTypeHTTP, Config: cfg,
		IntervalSec: 60, TimeoutMs: 500, FailThreshold: 1, AgentIDs: []int64{localID, remote.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	c2, err := st.CreateCheck(ctx, store.CreateCheckInput{
		Name: "Web", Type: models.CheckTypeHTTP, Config: cfg,
		IntervalSec: 60, TimeoutMs: 500, FailThreshold: 1, AgentIDs: []int64{localID, remote.ID},
	})
	if err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	if _, err := st.CreateMaintenanceWindow(ctx, store.CreateMaintenanceWindowInput{
		Title: "Patch", StartsAt: now.Add(-time.Hour), EndsAt: now.Add(time.Hour),
		Timezone: "UTC", Enabled: true, CheckIDs: []int64{c1.ID},
	}); err != nil {
		t.Fatal(err)
	}

	page, err := st.GetDefaultStatusPage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	settings := page.Settings
	settings.AllowedIntervals = []string{models.StatusInterval1h, models.StatusInterval1d}
	settings.DefaultInterval = models.StatusInterval1h
	settings.AllowedWindows = []string{models.StatusWindow24h}
	settings.DefaultWindow = models.StatusWindow24h
	settings.Groups = []models.StatusPageGroup{
		{Name: "Edge", CheckIDs: []int64{c1.ID, c2.ID}},
	}
	if _, err := st.UpdateStatusPage(ctx, page.ID, store.StatusPageWriteInput{
		Title: page.Title, Slug: page.Slug, Blurb: page.Blurb, IsDefault: true,
		CheckIDs: []int64{c1.ID, c2.ID}, Settings: settings,
	}); err != nil {
		t.Fatal(err)
	}

	pub, err := st.PublicStatusWithOpts(ctx, now, store.PublicStatusOpts{})
	if err != nil {
		t.Fatal(err)
	}
	byID := map[int64]models.PublicComponent{}
	for _, c := range pub.Components {
		byID[c.ID] = c
	}
	if byID[c1.ID].State != models.StateMaintenance {
		t.Fatalf("c1 state=%s", byID[c1.ID].State)
	}
	if byID[c2.ID].State == models.StateMaintenance {
		t.Fatalf("c2 unexpectedly maintenance")
	}
	if len(byID[c1.ID].Agents) < 2 {
		t.Fatalf("c1 agents=%d", len(byID[c1.ID].Agents))
	}
	if len(byID[c2.ID].Agents) < 2 {
		t.Fatalf("c2 agents=%d", len(byID[c2.ID].Agents))
	}
	if len(pub.Locations) != 2 {
		t.Fatalf("locations=%d %#v", len(pub.Locations), pub.Locations)
	}
	for _, loc := range pub.Locations {
		if len(loc.Checks) != 2 {
			t.Fatalf("location %s checks=%d", loc.Name, len(loc.Checks))
		}
	}
}
