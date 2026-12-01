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

func TestAgentStatusPageConfigRoundTrip(t *testing.T) {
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

	cfg, err := st.GetAgentStatusPageConfig(ctx, localID)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Enabled {
		t.Fatal("default must be disabled")
	}

	check, err := st.CreateCheck(ctx, store.CreateCheckInput{
		Name: "http-local", Type: models.CheckTypeHTTP,
		Config:      json.RawMessage(`{"url":"http://127.0.0.1","expected_status":200}`),
		IntervalSec: 30, TimeoutMs: 2000, Retries: 0, FailThreshold: 2,
		AgentIDs: []int64{localID},
	})
	if err != nil {
		t.Fatal(err)
	}

	before, err := st.GetAgent(ctx, localID)
	if err != nil {
		t.Fatal(err)
	}

	updated, err := st.UpdateAgentStatusPageConfig(ctx, localID, models.AgentStatusPageConfig{
		Enabled:            true,
		ListenAddr:         "0.0.0.0:8090",
		Title:              "Site A",
		Blurb:              "local",
		CheckIDs:           []int64{check.ID},
		RefreshIntervalSec: 45,
		DefaultInterval:    models.StatusInterval1h,
		AllowedIntervals:   []string{models.StatusInterval1h, models.StatusInterval1d},
		DefaultWindow:      models.StatusWindow24h,
		AllowedWindows:     []string{models.StatusWindow24h, models.StatusWindow7d},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !updated.Enabled || updated.Title != "Site A" || len(updated.CheckIDs) != 1 {
		t.Fatalf("updated=%#v", updated)
	}
	if updated.RefreshIntervalSec != 45 || updated.DefaultInterval != models.StatusInterval1h {
		t.Fatalf("history settings=%#v", updated)
	}

	after, err := st.GetAgent(ctx, localID)
	if err != nil {
		t.Fatal(err)
	}
	if after.ConfigVersion != before.ConfigVersion+1 {
		t.Fatalf("config_version before=%d after=%d", before.ConfigVersion, after.ConfigVersion)
	}

	snap, err := st.AgentConfigSnapshot(ctx, localID)
	if err != nil {
		t.Fatal(err)
	}
	if !snap.StatusPage.Enabled || snap.StatusPage.Title != "Site A" {
		t.Fatalf("snapshot status_page=%#v", snap.StatusPage)
	}

	_, err = st.UpdateAgentStatusPageConfig(ctx, localID, models.AgentStatusPageConfig{
		Enabled: true, ListenAddr: ":8090", Title: "x", CheckIDs: []int64{999999},
	})
	if err == nil {
		t.Fatal("expected error for unassigned check")
	}
}
