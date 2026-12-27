package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/db"
	"github.com/omidfarhang/status-omid-dev/internal/models"
)

func TestPublicEventsFollowHistoryAndGroup(t *testing.T) {
	ctx := context.Background()
	database, err := db.Open("sqlite://" + filepath.Join(t.TempDir(), "status.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	st := &Store{DB: database}
	agent, err := st.CreateAgent(ctx, CreateAgentInput{Name: "Edge", ControlDirection: models.ControlDirectionAgentToMain})
	if err != nil {
		t.Fatal(err)
	}
	createCheck := func(name string) int64 {
		check, err := st.CreateCheck(ctx, CreateCheckInput{
			Name: name, Type: models.CheckTypeTCP, Config: []byte(`{"host":"127.0.0.1","port":80}`),
			IntervalSec: 60, TimeoutMs: 500, FailThreshold: 1, AgentIDs: []int64{agent.ID},
		})
		if err != nil {
			t.Fatal(err)
		}
		return check.ID
	}
	primary, secondary := createCheck("API"), createCheck("Database")
	settings := models.DefaultStatusPageSettings()
	settings.Groups = []models.StatusPageGroup{{ID: "api", Name: "API", CheckIDs: []int64{primary}}}
	settings.DefaultWindow = "6h"
	settings.AllowedWindows = []string{"6h", "7d"}
	if _, err := st.UpdateStatusPageConfig(ctx, models.StatusPageConfig{
		Title: "Status", Settings: settings, CheckIDs: []int64{primary, secondary},
	}); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, time.June, 15, 12, 0, 0, 0, time.UTC)
	addIncident := func(checkID int64, opened time.Time, resolved time.Time) int64 {
		incident, err := st.OpenIncident(ctx, checkID, "Probe failed", opened)
		if err != nil {
			t.Fatal(err)
		}
		if !resolved.IsZero() {
			if _, err := st.ResolveOpenIncident(ctx, checkID, resolved); err != nil {
				t.Fatal(err)
			}
		}
		return incident.ID
	}
	inRange := addIncident(primary, now.Add(-31*time.Hour), now.Add(-27*time.Hour))
	addIncident(primary, now.Add(-8*time.Hour), now.Add(-7*time.Hour))
	addIncident(secondary, now.Add(-28*time.Hour), now.Add(-27*time.Hour))
	activeIncident := addIncident(primary, now.Add(-time.Hour), time.Time{})

	if _, err := st.CreateMaintenanceWindow(ctx, CreateMaintenanceWindowInput{
		Title: "Daily patching", StartsAt: now.Add(-75 * time.Hour), EndsAt: now.Add(-74 * time.Hour),
		Recurrence: models.RecurrenceDaily, Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateMaintenanceWindow(ctx, CreateMaintenanceWindowInput{
		Title: "Database only", StartsAt: now.Add(-27 * time.Hour), EndsAt: now.Add(-26*time.Hour + 15*time.Minute),
		CheckIDs: []int64{secondary}, Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	view, err := st.PublicStatusWithOpts(ctx, now, PublicStatusOpts{Group: "api", End: now.Add(-24 * time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Incidents) != 2 || view.Incidents[0].ID != activeIncident || view.Incidents[1].ID != inRange {
		t.Fatalf("want current open and overlapping resolved incident only, got %#v", view.Incidents)
	}
	if len(view.PastMaintenance) != 1 || !view.PastMaintenance[0].StartsAt.Equal(now.Add(-27*time.Hour)) {
		t.Fatalf("want completed occurrence inside the selected window, got %#v", view.PastMaintenance)
	}
	if len(view.PastMaintenance[0].CheckNames) != 1 || view.PastMaintenance[0].CheckNames[0] != "API" {
		t.Fatalf("expected only selected group names, got %#v", view.PastMaintenance[0].CheckNames)
	}
	if len(view.ScheduledMaintenance) != 1 || !view.ScheduledMaintenance[0].StartsAt.Equal(now.Add(21*time.Hour)) {
		t.Fatalf("expected upcoming occurrence independent of history, got %#v", view.ScheduledMaintenance)
	}
	week, err := st.PublicStatusWithOpts(ctx, now, PublicStatusOpts{Group: "api", Window: "7d"})
	if err != nil {
		t.Fatal(err)
	}
	if len(week.PastMaintenance) != 4 {
		t.Fatalf("expected all four completed occurrences, got %#v", week.PastMaintenance)
	}

	preview, err := st.ReadPublicHistory(ctx, now, PublicHistoryOpts{Preview: true})
	zone, zoneErr := time.LoadLocation("Pacific/Auckland")
	if zoneErr != nil {
		t.Fatal(zoneErr)
	}
	local, localErr := st.ReadPublicHistory(ctx, now, PublicHistoryOpts{Preview: true, Location: zone})
	if localErr != nil || local.Days[0].Date != "2026-06-16" || local.Days[0].Total != 0 || local.Days[1].Total != 2 {
		t.Fatalf("local history: %#v, %v", local, localErr)
	}
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Days) != 7 || preview.Days[0].Date != "2026-06-15" ||
		len(preview.ActiveIncidents) != 1 || preview.ActiveIncidents[0].ID != activeIncident {
		t.Fatalf("unexpected history preview: %#v", preview)
	}
	crowded := preview.Days[1]
	if crowded.Date != "2026-06-14" || crowded.Total != 4 || len(crowded.Events) != 3 ||
		crowded.Events[0].Maintenance == nil || crowded.Events[0].Maintenance.Title != "Database only" {
		t.Fatalf("preview should merge and cap events from all published checks: %#v", crowded)
	}
	date := now.Truncate(24*time.Hour).AddDate(0, 0, -1)
	detail, err := st.ReadPublicHistory(ctx, now, PublicHistoryOpts{Date: date})
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Days) != 1 || detail.Days[0].Date != crowded.Date || len(detail.Days[0].Events) != 4 {
		t.Fatalf("date link should include every event: %#v", detail)
	}

	if _, err := st.CreateStatusPage(ctx, StatusPageWriteInput{
		Title: "API only", Slug: "api-only", CustomHost: "api-status.example.test", CheckIDs: []int64{primary},
	}); err != nil {
		t.Fatal(err)
	}
	named, err := st.ReadPublicHistory(ctx, now, PublicHistoryOpts{Host: "api-status.example.test", Date: date})
	if err != nil {
		t.Fatal(err)
	}
	if named.Title != "API only" || len(named.Days) != 1 || named.Days[0].Total != 2 {
		t.Fatalf("expected only events published to the named page: %#v", named)
	}

	midnight := now.Truncate(24*time.Hour).AddDate(0, 0, -8)
	addIncident(secondary, midnight.Add(-time.Hour), midnight)
	if _, err := st.CreateMaintenanceWindow(ctx, CreateMaintenanceWindowInput{
		Title: "Midnight maintenance", StartsAt: midnight.Add(-time.Hour), EndsAt: midnight, Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	older, err := st.ReadPublicHistory(ctx, now, PublicHistoryOpts{Offset: 7})
	if err != nil {
		t.Fatal(err)
	}
	if older.TotalDays != 9 || len(older.Days) != 2 || older.Days[0].Total != 0 ||
		older.Days[1].Date != "2026-06-07" || older.Days[1].Total != 2 {
		t.Fatalf("expected both midnight completions on the second page: %#v", older)
	}
}
