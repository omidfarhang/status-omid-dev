package store_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/omidfarhang/status-omid-dev/internal/auth"
	"github.com/omidfarhang/status-omid-dev/internal/db"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

func openAssignStore(t *testing.T) (*store.Store, context.Context, int64) {
	t.Helper()
	sqlDB, err := db.Open("sqlite://" + filepath.Join(t.TempDir(), "assign.db"))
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
	return st, ctx, localID
}

func createHTTPCheck(t *testing.T, st *store.Store, ctx context.Context, name string, agentIDs []int64) *models.Check {
	t.Helper()
	cfg, _ := json.Marshal(map[string]any{"url": "https://example.com", "expected_status": 200})
	c, err := st.CreateCheck(ctx, store.CreateCheckInput{
		Name:          name,
		Type:          models.CheckTypeHTTP,
		Config:        cfg,
		IntervalSec:   60,
		TimeoutMs:     1000,
		FailThreshold: 2,
		AgentIDs:      agentIDs,
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestSetCheckAssignments(t *testing.T) {
	st, ctx, localID := openAssignStore(t)
	remote, err := st.CreateAgent(ctx, store.CreateAgentInput{
		Name:             "remote",
		ControlDirection: models.ControlDirectionAgentToMain,
	})
	if err != nil {
		t.Fatal(err)
	}
	c := createHTTPCheck(t, st, ctx, "c1", []int64{localID})

	updated, err := st.SetCheckAssignments(ctx, c.ID, []int64{localID, remote.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(updated.AgentIDs) != 2 {
		t.Fatalf("expected 2 agents, got %#v", updated.AgentIDs)
	}

	_, err = st.SetCheckAssignments(ctx, c.ID, nil)
	if err == nil {
		t.Fatal("expected error for empty assignments")
	}
}

func TestSetAgentAssignmentsRejectsLastDetach(t *testing.T) {
	st, ctx, localID := openAssignStore(t)
	remote, err := st.CreateAgent(ctx, store.CreateAgentInput{
		Name:             "remote",
		ControlDirection: models.ControlDirectionAgentToMain,
	})
	if err != nil {
		t.Fatal(err)
	}
	c := createHTTPCheck(t, st, ctx, "solo", []int64{localID})

	_, err = st.SetAgentAssignments(ctx, localID, nil)
	if err == nil {
		t.Fatal("expected reject when detaching last agent")
	}

	if _, err := st.SetCheckAssignments(ctx, c.ID, []int64{localID, remote.ID}); err != nil {
		t.Fatal(err)
	}
	a, err := st.SetAgentAssignments(ctx, localID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.AssignedCheckIDs) != 0 {
		t.Fatalf("expected empty assignments, got %#v", a.AssignedCheckIDs)
	}
	got, err := st.GetCheck(ctx, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.AgentIDs) != 1 || got.AgentIDs[0] != remote.ID {
		t.Fatalf("expected only remote left, got %#v", got.AgentIDs)
	}
}

func TestBulkAssignmentsAssignAndDetach(t *testing.T) {
	st, ctx, localID := openAssignStore(t)
	remote, err := st.CreateAgent(ctx, store.CreateAgentInput{
		Name:             "remote",
		ControlDirection: models.ControlDirectionAgentToMain,
	})
	if err != nil {
		t.Fatal(err)
	}
	c1 := createHTTPCheck(t, st, ctx, "a", []int64{localID})
	c2 := createHTTPCheck(t, st, ctx, "b", []int64{localID})

	if err := st.BulkAssignments(ctx, []int64{c1.ID, c2.ID}, []int64{remote.ID}, store.AssignmentOpAssign); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{c1.ID, c2.ID} {
		got, err := st.GetCheck(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if len(got.AgentIDs) != 2 {
			t.Fatalf("check %d expected 2 agents, got %#v", id, got.AgentIDs)
		}
	}

	if err := st.BulkAssignments(ctx, []int64{c1.ID, c2.ID}, []int64{remote.ID}, store.AssignmentOpDetach); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{c1.ID, c2.ID} {
		got, err := st.GetCheck(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if len(got.AgentIDs) != 1 || got.AgentIDs[0] != localID {
			t.Fatalf("check %d expected only local, got %#v", id, got.AgentIDs)
		}
	}

	err = st.BulkAssignments(ctx, []int64{c1.ID}, []int64{localID}, store.AssignmentOpDetach)
	if err == nil {
		t.Fatal("expected reject when bulk detach leaves zero agents")
	}
}
