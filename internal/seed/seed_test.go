package seed_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/auth"
	"github.com/omidfarhang/status-omid-dev/internal/db"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/seed"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

func TestSeedDemoIdempotent(t *testing.T) {
	sqlDB, err := db.Open("sqlite://" + filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	ctx := context.Background()
	if err := auth.EnsureLocalAgent(ctx, sqlDB); err != nil {
		t.Fatalf("local agent: %v", err)
	}

	st := &store.Store{DB: sqlDB}
	first, err := seed.SeedDemo(ctx, st)
	if err != nil {
		t.Fatalf("first seed: %v", err)
	}
	if first.Skipped {
		t.Fatal("first seed unexpectedly skipped")
	}
	if first.Checks < 4 {
		t.Fatalf("checks = %d, want >= 4", first.Checks)
	}
	if first.Results < first.Checks*10 {
		t.Fatalf("results = %d, too few for %d checks", first.Results, first.Checks)
	}
	if first.Incidents < 2 {
		t.Fatalf("incidents = %d, want >= 2", first.Incidents)
	}
	if first.OpenIncident < 1 {
		t.Fatalf("open incidents = %d, want >= 1", first.OpenIncident)
	}
	if !first.StatusPage {
		t.Fatal("expected status page to be published")
	}

	checks, err := st.ListChecks(ctx, store.ListChecksFilter{})
	if err != nil {
		t.Fatalf("list checks: %v", err)
	}
	if len(checks) != first.Checks {
		t.Fatalf("list checks = %d, seeded = %d", len(checks), first.Checks)
	}
	agentID, err := st.LocalAgentID(ctx)
	if err != nil {
		t.Fatalf("local agent id: %v", err)
	}
	for _, c := range checks {
		if len(c.AgentIDs) != 1 || c.AgentIDs[0] != agentID {
			t.Fatalf("check %q agents = %v, want [%d]", c.Name, c.AgentIDs, agentID)
		}
	}

	cfg, err := st.GetStatusPageConfig(ctx)
	if err != nil {
		t.Fatalf("status page config: %v", err)
	}
	if cfg.Title != "Demo Status" {
		t.Fatalf("status page title = %q", cfg.Title)
	}
	if len(cfg.CheckIDs) != first.Checks {
		t.Fatalf("status page checks = %d, want %d", len(cfg.CheckIDs), first.Checks)
	}

	pub, err := st.PublicStatus(ctx, time.Now().UTC())
	if err != nil {
		t.Fatalf("public status: %v", err)
	}
	if len(pub.Components) != first.Checks {
		t.Fatalf("public components = %d, want %d", len(pub.Components), first.Checks)
	}
	if len(pub.Incidents) < 1 {
		t.Fatal("expected public incidents")
	}
	if len(pub.ScheduledMaintenance) < 1 {
		t.Fatal("expected scheduled maintenance on public page")
	}
	var stripDaysWithData int
	for _, cell := range pub.Components[0].DayStrip {
		if cell.Status != models.DayNoData {
			stripDaysWithData++
		}
	}
	if stripDaysWithData < 20 {
		t.Fatalf("day strip data days = %d, want denser history", stripDaysWithData)
	}

	open, err := st.ListIncidents(ctx, store.ListIncidentsFilter{Status: models.IncidentOpen, Limit: 10})
	if err != nil {
		t.Fatalf("list open incidents: %v", err)
	}
	if len(open) < 1 {
		t.Fatal("expected at least one open incident")
	}
	resolved, err := st.ListIncidents(ctx, store.ListIncidentsFilter{Status: models.IncidentResolved, Limit: 10})
	if err != nil {
		t.Fatalf("list resolved incidents: %v", err)
	}
	if len(resolved) < 1 {
		t.Fatal("expected at least one resolved incident")
	}

	second, err := seed.SeedDemo(ctx, st)
	if err != nil {
		t.Fatalf("second seed: %v", err)
	}
	if !second.Skipped {
		t.Fatal("second seed should skip")
	}

	checks2, err := st.ListChecks(ctx, store.ListChecksFilter{})
	if err != nil {
		t.Fatalf("list checks after re-seed: %v", err)
	}
	if len(checks2) != len(checks) {
		t.Fatalf("check count changed after re-seed: %d → %d", len(checks), len(checks2))
	}
}

func TestSeedDemoRepairsStatusPage(t *testing.T) {
	sqlDB, err := db.Open("sqlite://" + filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	ctx := context.Background()
	if err := auth.EnsureLocalAgent(ctx, sqlDB); err != nil {
		t.Fatalf("local agent: %v", err)
	}
	st := &store.Store{DB: sqlDB}

	agentID, err := st.LocalAgentID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	c, err := st.CreateCheck(ctx, store.CreateCheckInput{
		Name:          "Demo — legacy check",
		Type:          models.CheckTypeHTTP,
		Config:        []byte(`{"url":"https://example.com","expected_status":200}`),
		IntervalSec:   60,
		TimeoutMs:     3000,
		FailThreshold: 1,
		AgentIDs:      []int64{agentID},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES ('demo_seeded', '1')`); err != nil {
		t.Fatal(err)
	}

	res, err := seed.SeedDemo(ctx, st)
	if err != nil {
		t.Fatalf("repair seed: %v", err)
	}
	if res.Skipped || !res.Repaired || !res.StatusPage {
		t.Fatalf("unexpected repair result %#v", res)
	}
	cfg, err := st.GetStatusPageConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.CheckIDs) != 1 || cfg.CheckIDs[0] != c.ID {
		t.Fatalf("status page check_ids = %#v", cfg.CheckIDs)
	}

	again, err := seed.SeedDemo(ctx, st)
	if err != nil {
		t.Fatal(err)
	}
	if !again.Skipped {
		t.Fatal("expected skip after repair")
	}
}
