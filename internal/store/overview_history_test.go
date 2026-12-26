package store_test

import (
	"testing"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

func TestOverviewDiagnostics(t *testing.T) {
	st, ctx, local := openAssignStore(t)
	remote, err := st.CreateAgent(ctx, store.CreateAgentInput{Name: "Edge", ControlDirection: models.ControlDirectionAgentToMain})
	if err != nil {
		t.Fatal(err)
	}
	check := createHTTPCheck(t, st, ctx, "API", []int64{local, remote.ID})
	createHTTPCheck(t, st, ctx, "Edge only", []int64{remote.ID})
	now := time.Now().UTC()
	if err := st.TouchAgentHeartbeat(ctx, local, ""); err != nil {
		t.Fatal(err)
	}
	for range check.FailThreshold {
		if _, _, err := st.UpsertRuntime(ctx, check.ID, local, false, 0, "timeout", now, check.FailThreshold); err != nil {
			t.Fatal(err)
		}
	}
	overview, err := st.Overview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	problem := overview.Problems[check.ID]
	if problem == nil || problem.Locations != 2 || problem.Failing != 1 || problem.Message != "timeout" || problem.CheckedAt == nil || !problem.CheckedAt.Equal(now) {
		t.Fatalf("unexpected diagnostic: %+v", problem)
	}
	if len(overview.OfflineAgents) != 1 || overview.OfflineAgents[0].ID != remote.ID || overview.OfflineAgents[0].Uncovered != 1 {
		t.Fatalf("unexpected offline coverage: %+v", overview.OfflineAgents)
	}
}

func TestOverviewHistoryWindows(t *testing.T) {
	st, ctx, agentID := openAssignStore(t)
	first := createHTTPCheck(t, st, ctx, "first", []int64{agentID})
	second := createHTTPCheck(t, st, ctx, "second", []int64{agentID})
	now := time.Date(2026, 12, 26, 0, 15, 30, 0, time.UTC)
	for _, result := range []store.InsertResultInput{
		{ID: "success", CheckID: first.ID, AgentID: agentID, OK: true, CheckedAt: now},
		{ID: "failure", CheckID: second.ID, AgentID: agentID, CheckedAt: now},
		{ID: "old", CheckID: first.ID, AgentID: agentID, CheckedAt: now.Add(-time.Hour)},
	} {
		if _, err := st.InsertResult(ctx, result); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.OpenIncident(ctx, second.ID, "failure", now); err != nil {
		t.Fatal(err)
	}
	for _, preset := range []struct {
		window      string
		count       int
		first, last string
	}{
		{"1h", 60, "23:16", "00:15"},
		{"3h", 180, "21:16", "00:15"},
		{"6h", 360, "18:16", "00:15"},
		{"24h", 24, "01:00", "00:00"},
		{"7d", 7, "2026-12-20", "2026-12-26"},
		{"30d", 30, "2026-11-27", "2026-12-26"},
		{"90d", 90, "2026-09-28", "2026-12-26"},
		{"1y", 365, "2025-12-27", "2026-12-26"},
	} {
		t.Run(preset.window, func(t *testing.T) {
			history, window, err := st.OverviewHistory(ctx, preset.window, now)
			if err != nil {
				t.Fatal(err)
			}
			if window != preset.window || len(history) != preset.count {
				t.Fatalf("got %s with %d buckets", window, len(history))
			}
			last := history[len(history)-1]
			expectedStart := "2026-12-26T00:00:00Z"
			if preset.count >= 60 && len(preset.last) == 5 {
				expectedStart = "2026-12-26T00:15:00Z"
			}
			if history[0].Bucket != preset.first || last.Bucket != preset.last || last.ResultTotal != 2 || last.UptimePct != 50 || last.IncidentsOpened != 1 || last.Start != expectedStart {
				t.Fatalf("unexpected range: first=%+v last=%+v", history[0], last)
			}
			if window == "1h" && history[0].ResultTotal != 0 {
				t.Fatal("included a result outside the last hour")
			}
		})
	}
	for _, ids := range [][]int64{{first.ID}, {}} {
		history, _, err := st.OverviewHistoryForChecks(ctx, "1h", now, ids)
		if err != nil {
			t.Fatal(err)
		}
		last := history[len(history)-1]
		if last.ResultTotal != len(ids) || last.ResultOK != len(ids) || last.IncidentsOpened != 0 {
			t.Fatalf("unexpected scoped history for %v: %+v", ids, last)
		}
	}
}
