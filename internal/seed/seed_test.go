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
	if first.Maintenance < 3 {
		t.Fatalf("maintenance windows = %d, want >= 3", first.Maintenance)
	}
	if first.Channels < 2 {
		t.Fatalf("alert channels = %d, want >= 2", first.Channels)
	}
	if first.Rules < 2 {
		t.Fatalf("alert rules = %d, want >= 2", first.Rules)
	}
	if first.AlertEvents < 3 {
		t.Fatalf("alert events = %d, want >= 3", first.AlertEvents)
	}

	checks, _, err := st.ListChecks(ctx, store.ListChecksFilter{})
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
	var sawWarn, sawDown bool
	for _, c := range checks {
		if len(c.AgentIDs) != 1 || c.AgentIDs[0] != agentID {
			t.Fatalf("check %q agents = %v, want [%d]", c.Name, c.AgentIDs, agentID)
		}
		switch c.State {
		case models.StateWarn:
			sawWarn = true
		case models.StateDown:
			sawDown = true
		}
	}
	if !sawWarn {
		t.Fatal("expected at least one demo check in warn state (SSL)")
	}
	if !sawDown {
		t.Fatal("expected at least one demo check in down state")
	}

	pages, _, err := st.ListStatusPages(ctx, store.ListStatusPagesFilter{})
	if err != nil {
		t.Fatalf("list status pages: %v", err)
	}
	if len(pages) != 3 {
		t.Fatalf("status pages = %d, want 3", len(pages))
	}
	bySlug := map[string]models.StatusPageConfig{}
	for _, p := range pages {
		bySlug[p.Slug] = p
	}
	def := bySlug["default"]
	if !def.IsDefault || def.Title != "Demo Status" {
		t.Fatalf("default page = %#v", def)
	}
	if len(def.CheckIDs) != first.Checks {
		t.Fatalf("default page checks = %d, want %d", len(def.CheckIDs), first.Checks)
	}
	if _, ok := bySlug["website"]; !ok {
		t.Fatal("missing website status page")
	}
	if _, ok := bySlug["network"]; !ok {
		t.Fatal("missing network status page")
	}
	if len(bySlug["website"].CheckIDs) == 0 || len(bySlug["network"].CheckIDs) == 0 {
		t.Fatalf("expected non-empty website/network pages: website=%v network=%v",
			bySlug["website"].CheckIDs, bySlug["network"].CheckIDs)
	}

	pub, err := st.PublicStatus(ctx, time.Now().UTC())
	if err != nil {
		t.Fatalf("public status: %v", err)
	}
	if len(pub.Components) != first.Checks {
		t.Fatalf("public components = %d, want %d", len(pub.Components), first.Checks)
	}
	pubWeb, err := st.PublicStatusWithOpts(ctx, time.Now().UTC(), store.PublicStatusOpts{Slug: "website"})
	if err != nil {
		t.Fatalf("public website: %v", err)
	}
	if pubWeb.Title != "Demo Website" || len(pubWeb.Components) == 0 {
		t.Fatalf("website public = title=%q comps=%d", pubWeb.Title, len(pubWeb.Components))
	}
	if len(pub.Incidents) < 1 {
		t.Fatal("expected public incidents")
	}
	if len(pub.ScheduledMaintenance) < 1 {
		t.Fatal("expected scheduled maintenance on public page")
	}
	windows, _, err := st.ListMaintenanceWindows(ctx, store.ListMaintenanceWindowsFilter{})
	if err != nil {
		t.Fatalf("list maintenance: %v", err)
	}
	if len(windows) < 3 {
		t.Fatalf("maintenance windows = %d, want >= 3", len(windows))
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

	open, _, err := st.ListIncidents(ctx, store.ListIncidentsFilter{Status: models.IncidentOpen, Limit: 10})
	if err != nil {
		t.Fatalf("list open incidents: %v", err)
	}
	if len(open) < 1 {
		t.Fatal("expected at least one open incident")
	}
	resolved, _, err := st.ListIncidents(ctx, store.ListIncidentsFilter{Status: models.IncidentResolved, Limit: 10})
	if err != nil {
		t.Fatalf("list resolved incidents: %v", err)
	}
	if len(resolved) < 1 {
		t.Fatal("expected at least one resolved incident")
	}

	channels, _, err := st.ListAlertChannels(ctx, store.ListAlertChannelsFilter{})
	if err != nil {
		t.Fatalf("list alert channels: %v", err)
	}
	if len(channels) < 2 {
		t.Fatalf("alert channels = %d, want >= 2", len(channels))
	}
	rules, _, err := st.ListAlertRules(ctx, store.ListAlertRulesFilter{})
	if err != nil {
		t.Fatalf("list alert rules: %v", err)
	}
	if len(rules) < 2 {
		t.Fatalf("alert rules = %d, want >= 2", len(rules))
	}
	events, _, err := st.ListAlertEvents(ctx, store.ListAlertEventsFilter{Limit: 20})
	if err != nil {
		t.Fatalf("list alert events: %v", err)
	}
	if len(events) < 3 {
		t.Fatalf("alert events = %d, want >= 3", len(events))
	}

	second, err := seed.SeedDemo(ctx, st)
	if err != nil {
		t.Fatalf("second seed: %v", err)
	}
	if !second.Skipped {
		t.Fatal("second seed should skip")
	}

	checks2, _, err := st.ListChecks(ctx, store.ListChecksFilter{})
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
	if res.Maintenance < 3 {
		t.Fatalf("repair maintenance = %d, want >= 3", res.Maintenance)
	}
	if res.Channels < 2 || res.Rules < 2 || res.AlertEvents < 3 {
		t.Fatalf("repair alerts = channels=%d rules=%d events=%d", res.Channels, res.Rules, res.AlertEvents)
	}
	pages, _, err := st.ListStatusPages(ctx, store.ListStatusPagesFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 3 {
		t.Fatalf("status pages after repair = %d, want 3", len(pages))
	}
	cfg, err := st.GetStatusPageConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.CheckIDs) != 1 || cfg.CheckIDs[0] != c.ID {
		t.Fatalf("status page check_ids = %#v", cfg.CheckIDs)
	}
	windows, _, err := st.ListMaintenanceWindows(ctx, store.ListMaintenanceWindowsFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(windows) < 3 {
		t.Fatalf("maintenance after repair = %d, want >= 3", len(windows))
	}
	channels, _, err := st.ListAlertChannels(ctx, store.ListAlertChannelsFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(channels) < 2 {
		t.Fatalf("alert channels after repair = %d, want >= 2", len(channels))
	}
	rules, _, err := st.ListAlertRules(ctx, store.ListAlertRulesFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) < 2 {
		t.Fatalf("alert rules after repair = %d, want >= 2", len(rules))
	}

	again, err := seed.SeedDemo(ctx, st)
	if err != nil {
		t.Fatal(err)
	}
	if !again.Skipped {
		t.Fatal("expected skip after repair")
	}
}
