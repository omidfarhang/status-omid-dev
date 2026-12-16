package scheduler_test

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/auth"
	"github.com/omidfarhang/status-omid-dev/internal/db"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/scheduler"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

func setup(t *testing.T) (*store.Store, *scheduler.Engine, int64, int64) {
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
	eng := &scheduler.Engine{Store: st}
	agentID, err := st.LocalAgentID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	c, err := st.CreateCheck(ctx, store.CreateCheckInput{
		Name:          "probe",
		Type:          models.CheckTypeHTTP,
		Config:        []byte(`{"url":"http://127.0.0.1:1"}`),
		IntervalSec:   60,
		TimeoutMs:     1000,
		FailThreshold: 3,
		AgentIDs:      []int64{agentID},
	})
	if err != nil {
		t.Fatal(err)
	}
	return st, eng, c.ID, agentID
}

func TestFailThresholdOpensIncidentAndRecovers(t *testing.T) {
	st, eng, checkID, agentID := setup(t)
	ctx := context.Background()
	now := time.Now().UTC()

	for i := 0; i < 2; i++ {
		if err := eng.IngestOutcome(ctx, checkID, agentID, false, 10, "fail", now.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatal(err)
		}
		c, _ := st.GetCheck(ctx, checkID)
		if c.State != models.StateUnknown && c.State != models.StateUp {
			// Before threshold should not be down.
			if c.State == models.StateDown {
				t.Fatalf("down too early at failure %d", i+1)
			}
		}
	}

	if err := eng.IngestOutcome(ctx, checkID, agentID, false, 10, "fail", now.Add(3*time.Second)); err != nil {
		t.Fatal(err)
	}
	c, err := st.GetCheck(ctx, checkID)
	if err != nil {
		t.Fatal(err)
	}
	if c.State != models.StateDown {
		t.Fatalf("state = %s, want down", c.State)
	}
	incs, err := st.ListIncidentsForCheck(ctx, checkID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(incs) != 1 || incs[0].Status != models.IncidentOpen {
		t.Fatalf("expected 1 open incident, got %#v", incs)
	}

	if err := eng.IngestOutcome(ctx, checkID, agentID, true, 5, "ok", now.Add(4*time.Second)); err != nil {
		t.Fatal(err)
	}
	c, _ = st.GetCheck(ctx, checkID)
	if c.State != models.StateUp {
		t.Fatalf("state = %s, want up", c.State)
	}
	incs, _ = st.ListIncidentsForCheck(ctx, checkID, 10)
	if len(incs) != 1 || incs[0].Status != models.IncidentResolved {
		t.Fatalf("expected resolved incident, got %#v", incs)
	}
}

func TestIdempotentResultReplay(t *testing.T) {
	st, eng, checkID, agentID := setup(t)
	ctx := context.Background()
	in := store.InsertResultInput{
		ID:        "11111111-1111-1111-1111-111111111111",
		CheckID:   checkID,
		AgentID:   agentID,
		OK:        true,
		LatencyMs: 12,
		Message:   "ok",
		CheckedAt: time.Now().UTC(),
	}
	if err := eng.IngestResult(ctx, in); err != nil {
		t.Fatal(err)
	}
	if err := eng.IngestResult(ctx, in); err != nil {
		t.Fatal(err)
	}
	results, err := st.ListResultsForCheck(ctx, checkID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result after replay, got %d", len(results))
	}
}

func TestSSLWarnBecomesWarnState(t *testing.T) {
	st, eng, _, agentID := setup(t)
	ctx := context.Background()
	c, err := st.CreateCheck(ctx, store.CreateCheckInput{
		Name:          "ssl",
		Type:          models.CheckTypeSSL,
		Config:        []byte(`{"host":"example.com","port":443,"warn_days":30,"crit_days":7}`),
		IntervalSec:   60,
		TimeoutMs:     1000,
		FailThreshold: 1,
		AgentIDs:      []int64{agentID},
	})
	if err != nil {
		t.Fatal(err)
	}
	msg := "ssl_warn: 12 days remaining (expires 2030-01-01T00:00:00Z)"
	if err := eng.IngestOutcome(ctx, c.ID, agentID, true, 8, msg, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetCheck(ctx, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != models.StateWarn {
		t.Fatalf("state = %s, want warn", got.State)
	}
	incidents, err := st.ListIncidentsForCheck(ctx, c.ID, 10)
	if err != nil || len(incidents) != 0 {
		t.Fatalf("SSL warning should not create an incident: %#v, %v", incidents, err)
	}
}

func TestDisabledIncidentLoggingKeepsCheckStateAndResults(t *testing.T) {
	st, eng, _, agentID := setup(t)
	ctx := context.Background()
	enabled := false
	check, err := st.CreateCheck(ctx, store.CreateCheckInput{
		Name: "no incidents", Type: models.CheckTypeTCP, Config: []byte(`{"host":"127.0.0.1","port":1}`),
		IntervalSec: 60, TimeoutMs: 500, FailThreshold: 1,
		AgentIDs: []int64{agentID}, IncidentLoggingEnabled: &enabled,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := eng.IngestOutcome(ctx, check.ID, agentID, false, 1, "fail", time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetCheckDetail(ctx, check.ID, store.CheckStatsOpts{Window: "24h"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Check.State != models.StateDown || len(got.Incidents) != 0 {
		t.Fatalf("expected down with no incidents, got state %q, incidents %#v", got.Check.State, got.Incidents)
	}
	if len(got.Results) != 1 || got.Results[0].OK {
		t.Fatal("disabling incidents should still record probe history")
	}
}

func TestMultiAgentIncidentChangesSeverityAndRecovers(t *testing.T) {
	st, eng, checkID, localID := setup(t)
	ctx := context.Background()
	remote, err := st.CreateAgent(ctx, store.CreateAgentInput{Name: "edge", ControlDirection: models.ControlDirectionAgentToMain})
	if err != nil {
		t.Fatal(err)
	}
	c, err := st.GetCheck(ctx, checkID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.UpdateCheck(ctx, checkID, store.UpdateCheckInput{
		Name: c.Name, Type: c.Type, Config: []byte(c.ConfigJSON),
		IntervalSec: c.IntervalSec, TimeoutMs: c.TimeoutMs, Retries: c.Retries,
		FailThreshold: 1, AgentIDs: []int64{localID, remote.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.TouchAgentHeartbeat(ctx, remote.ID, "test"); err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC()
	if err := eng.IngestOutcome(ctx, checkID, localID, true, 10, "ok", now); err != nil {
		t.Fatal(err)
	}
	if err := eng.IngestOutcome(ctx, checkID, remote.ID, false, 10, "fail", now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetCheck(ctx, checkID)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != models.StateWarn {
		t.Fatalf("partial down state=%s, want warn", got.State)
	}
	incs, err := st.ListIncidentsForCheck(ctx, checkID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(incs) != 1 || incs[0].Severity != models.IncidentMinor || incs[0].Status != models.IncidentOpen {
		t.Fatalf("expected one open minor incident, got %#v", incs)
	}
	if scope := incs[0].FailureScope; scope == nil || scope.AssignedCount != 2 || !slices.Equal(scope.Locations, []string{"edge"}) {
		t.Fatalf("unexpected partial failure scope: %+v", scope)
	}
	incidentID := incs[0].ID

	if err := eng.IngestOutcome(ctx, checkID, localID, false, 10, "fail", now.Add(2*time.Second)); err != nil {
		t.Fatal(err)
	}
	got, err = st.GetCheck(ctx, checkID)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != models.StateDown {
		t.Fatalf("all locations down state=%s, want down", got.State)
	}
	incs, err = st.ListIncidentsForCheck(ctx, checkID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(incs) != 1 || incs[0].ID != incidentID || incs[0].Status != models.IncidentOpen || incs[0].Severity != models.IncidentMajor {
		t.Fatalf("expected original incident to become major, got %#v", incs)
	}
	if scope := incs[0].FailureScope; !scope.AllLocationsDown() {
		t.Fatalf("expected all locations down: %+v", scope)
	}
	if err := eng.IngestOutcome(ctx, checkID, localID, true, 10, "ok", now.Add(3*time.Second)); err != nil {
		t.Fatal(err)
	}
	incident, err := st.GetIncident(ctx, incidentID)
	if err != nil || incident.Status != models.IncidentOpen || incident.Severity != models.IncidentMinor {
		t.Fatalf("expected original incident to stay open as minor, got %#v, %v", incident, err)
	}
	if scope := incident.FailureScope; scope == nil || !slices.Equal(scope.Locations, []string{"edge"}) {
		t.Fatalf("expected only the remaining failure: %+v", scope)
	}
	if err := eng.IngestOutcome(ctx, checkID, remote.ID, true, 10, "ok", now.Add(4*time.Second)); err != nil {
		t.Fatal(err)
	}
	detail, err := st.GetIncidentDetail(ctx, incidentID)
	if err != nil || detail.Status != models.IncidentResolved || detail.PeakSeverity != models.IncidentMajor {
		t.Fatalf("expected resolved incident with major peak, got %#v, %v", detail, err)
	}
	if scope := detail.FailureScope; !scope.AllLocationsDown() {
		t.Fatalf("expected resolved incident to retain its peak scope: %+v", scope)
	}
	want := []string{models.IncidentMinor, models.IncidentMajor, models.IncidentMinor, ""}
	if len(detail.Updates) != len(want) {
		t.Fatalf("unexpected timeline: %#v", detail.Updates)
	}
	for index, severity := range want {
		if detail.Updates[index].Severity != severity {
			t.Fatalf("timeline update %d severity = %q, want %q", index, detail.Updates[index].Severity, severity)
		}
	}
}

func TestRejectUnassignedIngest(t *testing.T) {
	st, eng, checkID, _ := setup(t)
	ctx := context.Background()
	other, err := st.CreateAgent(ctx, store.CreateAgentInput{Name: "other", ControlDirection: models.ControlDirectionAgentToMain})
	if err != nil {
		t.Fatal(err)
	}
	err = eng.IngestOutcome(ctx, checkID, other.ID, true, 1, "ok", time.Now().UTC())
	if err != store.ErrNotAssigned {
		t.Fatalf("err = %v, want ErrNotAssigned", err)
	}
}
