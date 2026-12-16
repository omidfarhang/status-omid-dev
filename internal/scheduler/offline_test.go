package scheduler

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/auth"
	"github.com/omidfarhang/status-omid-dev/internal/db"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

func setupOfflineTest(t *testing.T) (*store.Store, *Engine) {
	t.Helper()
	sqlDB, err := db.Open("sqlite://" + filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	ctx := context.Background()
	if err := auth.EnsureLocalAgent(ctx, sqlDB); err != nil {
		t.Fatal(err)
	}
	st := &store.Store{DB: sqlDB}
	return st, &Engine{Store: st}
}

func TestSweepOfflineSoleAssigneeUnknown(t *testing.T) {
	st, eng := setupOfflineTest(t)
	ctx := context.Background()
	agent, err := st.CreateAgent(ctx, store.CreateAgentInput{Name: "solo", ControlDirection: models.ControlDirectionAgentToMain})
	if err != nil {
		t.Fatal(err)
	}
	check, err := st.CreateCheck(ctx, store.CreateCheckInput{
		Name:          "solo-check",
		Type:          models.CheckTypeTCP,
		Config:        []byte(`{"host":"127.0.0.1","port":1}`),
		IntervalSec:   60,
		TimeoutMs:     500,
		FailThreshold: 1,
		AgentIDs:      []int64{agent.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.TouchAgentHeartbeat(ctx, agent.ID, "1"); err != nil {
		t.Fatal(err)
	}
	if err := eng.IngestOutcome(ctx, check.ID, agent.ID, true, 1, "ok", time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	c, err := st.GetCheck(ctx, check.ID)
	if err != nil {
		t.Fatal(err)
	}
	if c.State != models.StateUp {
		t.Fatalf("want up, got %s", c.State)
	}

	_, err = st.DB.ExecContext(ctx, `UPDATE agents SET last_seen = ? WHERE id = ?`,
		time.Now().UTC().Add(-2*time.Minute).Format(time.RFC3339Nano), agent.ID)
	if err != nil {
		t.Fatal(err)
	}

	sweepOffline(ctx, st, eng)

	c, err = st.GetCheck(ctx, check.ID)
	if err != nil {
		t.Fatal(err)
	}
	if c.State != models.StateUnknown {
		t.Fatalf("want unknown after offline sweeper, got %s", c.State)
	}
	got, err := st.GetAgent(ctx, agent.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Online {
		t.Fatal("remote agent should be offline after sweeper")
	}
	incidents, err := st.ListIncidentsForCheck(ctx, check.ID, 10)
	if err != nil || len(incidents) != 0 {
		t.Fatalf("agent silence should not create an incident: %#v, %v", incidents, err)
	}
}

func TestSweepOfflineEscalatesConfirmedFailure(t *testing.T) {
	st, eng := setupOfflineTest(t)
	ctx := context.Background()
	localID, err := st.LocalAgentID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	remote, err := st.CreateAgent(ctx, store.CreateAgentInput{Name: "healthy", ControlDirection: models.ControlDirectionAgentToMain})
	if err != nil {
		t.Fatal(err)
	}
	check, err := st.CreateCheck(ctx, store.CreateCheckInput{
		Name: "multi-location", Type: models.CheckTypeTCP, Config: []byte(`{"host":"127.0.0.1","port":1}`),
		IntervalSec: 60, TimeoutMs: 500, FailThreshold: 1, AgentIDs: []int64{localID, remote.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	checkID := check.ID
	if err := st.TouchAgentHeartbeat(ctx, remote.ID, "test"); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if err := eng.IngestOutcome(ctx, checkID, remote.ID, true, 1, "ok", now.Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := eng.IngestOutcome(ctx, checkID, localID, false, 1, "fail", now); err != nil {
		t.Fatal(err)
	}
	incidents, err := st.ListIncidentsForCheck(ctx, checkID, 10)
	if err != nil || len(incidents) != 1 || incidents[0].Severity != models.IncidentMinor {
		t.Fatalf("expected one minor incident before sweep: %#v, %v", incidents, err)
	}
	incidentID := incidents[0].ID

	if _, err := st.DB.ExecContext(ctx, `UPDATE agents SET last_seen = ? WHERE id = ?`,
		now.Add(-2*time.Minute).Format(time.RFC3339Nano), remote.ID); err != nil {
		t.Fatal(err)
	}
	sweepOffline(ctx, st, eng)

	check, err = st.GetCheck(ctx, checkID)
	if err != nil || check.State != models.StateDown {
		t.Fatalf("expected check to be down after sweep: %#v, %v", check, err)
	}
	incidents, err = st.ListIncidentsForCheck(ctx, checkID, 10)
	if err != nil || len(incidents) != 1 || incidents[0].ID != incidentID || incidents[0].Severity != models.IncidentMajor {
		t.Fatalf("expected sweep to escalate the existing incident: %#v, %v", incidents, err)
	}
	if scope := incidents[0].FailureScope; scope == nil || scope.AssignedCount != 2 || len(scope.Locations) != 1 || scope.AllLocationsDown() {
		t.Fatalf("offline location must not count as failing: %+v", scope)
	}
}
