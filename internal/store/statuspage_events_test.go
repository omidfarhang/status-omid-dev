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
		Title: "Database only", StartsAt: now.Add(-27 * time.Hour), EndsAt: now.Add(-26 * time.Hour),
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
}
