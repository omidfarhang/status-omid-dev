package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/db"
	"github.com/omidfarhang/status-omid-dev/internal/models"
)

func TestPublicLocationStatus(t *testing.T) {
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
	if _, err := st.UpdateStatusPageConfig(ctx, models.StatusPageConfig{
		Title: "Status", Settings: settings, CheckIDs: []int64{primary, secondary},
	}); err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, time.June, 15, 12, 0, 0, 0, time.UTC)
	result := func(id int64, ok bool, msg string) {
		t.Helper()
		if _, _, err := st.UpsertRuntime(ctx, id, agent.ID, ok, 0, msg, now, 1); err != nil {
			t.Fatal(err)
		}
	}
	assertLocation := func(at time.Time, group, want string, wantChecks int) {
		t.Helper()
		pub, err := st.PublicStatusWithOpts(ctx, at, PublicStatusOpts{
			Group: group, SkipEvents: true, End: at.Add(-time.Hour),
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(pub.Locations) != 1 {
			t.Fatalf("locations = %d, want 1", len(pub.Locations))
		}
		loc := pub.Locations[0]
		if loc.Status != want || len(loc.Checks) != wantChecks {
			t.Fatalf("location status = %s with %d checks, want %s with %d checks", loc.Status, len(loc.Checks), want, wantChecks)
		}
	}
	assertLocation(now, "", models.PublicUnknown, 2)
	result(secondary, true, "")
	assertLocation(now, "", models.PublicLimitedData, 2)
	result(primary, true, "")
	assertLocation(now, "", models.PublicOperational, 2)
	now = now.Add(time.Minute)
	result(primary, false, "")
	assertLocation(now, "", models.PublicPartialOutage, 2)
	assertLocation(now, "api", models.PublicMajorOutage, 1)
	result(secondary, false, "")
	assertLocation(now, "", models.PublicMajorOutage, 2)
	assertLocation(now.Add(3*time.Minute-time.Second), "", models.PublicMajorOutage, 2)
	assertLocation(now.Add(3*time.Minute), "", models.PublicUnknown, 2)
	now = now.Add(time.Minute)
	result(primary, true, "ssl_warn: certificate expires soon")
	result(secondary, true, "")
	assertLocation(now, "", models.PublicDegraded, 2)
	now = now.Add(time.Minute)
	result(secondary, true, "ssl_warn: certificate expires soon")
	assertLocation(now, "", models.PublicDegraded, 2)
	if _, err := st.CreateMaintenanceWindow(ctx, CreateMaintenanceWindowInput{
		Title: "Patch", StartsAt: now, EndsAt: now.Add(time.Hour), Enabled: true,
		CheckIDs: []int64{primary, secondary},
	}); err != nil {
		t.Fatal(err)
	}
	assertLocation(now, "", models.PublicMaintenance, 2)
}
