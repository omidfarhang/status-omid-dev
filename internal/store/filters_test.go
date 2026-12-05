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

func TestListChecksAndIncidentsFilters(t *testing.T) {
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

	localID, err := st.LocalAgentID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	remote, err := st.CreateAgent(ctx, store.CreateAgentInput{Name: "remote", ControlDirection: models.ControlDirectionAgentToMain})
	if err != nil {
		t.Fatal(err)
	}

	cfg, _ := json.Marshal(map[string]any{"url": "http://127.0.0.1:9", "expected_status": 200})
	c1, err := st.CreateCheck(ctx, store.CreateCheckInput{
		Name: "HTTP one", Type: models.CheckTypeHTTP, Config: cfg,
		IntervalSec: 60, TimeoutMs: 500, FailThreshold: 2, AgentIDs: []int64{localID},
	})
	if err != nil {
		t.Fatal(err)
	}
	c2, err := st.CreateCheck(ctx, store.CreateCheckInput{
		Name: "TCP two", Type: models.CheckTypeTCP, Config: json.RawMessage(`{"host":"127.0.0.1","port":9}`),
		IntervalSec: 60, TimeoutMs: 500, FailThreshold: 2, AgentIDs: []int64{remote.ID},
	})
	if err != nil {
		t.Fatal(err)
	}

	list, _, err := st.ListChecks(ctx, store.ListChecksFilter{Type: models.CheckTypeHTTP})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != c1.ID {
		t.Fatalf("type filter: %#v", list)
	}

	aid := remote.ID
	list, _, err = st.ListChecks(ctx, store.ListChecksFilter{AgentID: &aid})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != c2.ID {
		t.Fatalf("agent filter: %#v", list)
	}

	now := time.Now().UTC()
	inc, err := st.OpenIncident(ctx, c1.ID, "down", now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.InsertResult(ctx, store.InsertResultInput{
		ID: "r1", CheckID: c1.ID, AgentID: localID, OK: false, Message: "fail", CheckedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	incs, _, err := st.ListIncidents(ctx, store.ListIncidentsFilter{CheckID: &c1.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(incs) != 1 || incs[0].ID != inc.ID {
		t.Fatalf("check_id filter: %#v", incs)
	}

	incs, _, err = st.ListIncidents(ctx, store.ListIncidentsFilter{AgentID: &localID})
	if err != nil {
		t.Fatal(err)
	}
	if len(incs) != 1 {
		t.Fatalf("agent_id filter expected 1, got %#v", incs)
	}

	incs, _, err = st.ListIncidents(ctx, store.ListIncidentsFilter{AgentID: &remote.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(incs) != 0 {
		t.Fatalf("agent_id filter expected 0 for remote, got %#v", incs)
	}

	stats, err := st.CheckStats(ctx, c1.ID, now, store.CheckStatsOpts{Window: "24h"})
	if err != nil {
		t.Fatal(err)
	}
	if stats.HistoryWindow != "24h" || len(stats.History) != 24 {
		t.Fatalf("check history 24h: window=%s buckets=%d", stats.HistoryWindow, len(stats.History))
	}
}
