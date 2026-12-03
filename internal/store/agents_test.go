package store_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/auth"
	"github.com/omidfarhang/status-omid-dev/internal/db"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

func TestAgentHeartbeatOfflineAndSnapshot(t *testing.T) {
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

	a, err := st.CreateAgent(ctx, store.CreateAgentInput{Name: "r1", ControlDirection: models.ControlDirectionAgentToMain})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.ApplyAgentHello(ctx, a.ID, "1.2.3", map[string]string{"region": "eu"}, []string{"http", "tcp"}); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetAgent(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Online || got.Version == nil || *got.Version != "1.2.3" || got.LastSeen == nil {
		t.Fatalf("heartbeat not applied: %#v", got)
	}
	if !containsAll(got.LabelsJSON, "eu", "http", "capabilities") {
		t.Fatalf("labels/capabilities not merged: %s", got.LabelsJSON)
	}

	snap, err := st.AgentConfigSnapshot(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if snap.ConfigVersion != got.ConfigVersion || snap.Checks == nil {
		t.Fatalf("snapshot: %#v", snap)
	}

	// Stale remote goes offline; local stays online.
	localID, err := st.LocalAgentID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = sqlDB.ExecContext(ctx, `UPDATE agents SET online = 1, last_seen = ? WHERE id = ?`,
		time.Now().UTC().Add(-2*time.Minute).Format(time.RFC3339Nano), a.ID)
	_, _ = sqlDB.ExecContext(ctx, `UPDATE agents SET online = 1, last_seen = ? WHERE id = ?`,
		time.Now().UTC().Add(-2*time.Minute).Format(time.RFC3339Nano), localID)

	offline, err := st.MarkAgentsOffline(ctx, time.Now().UTC().Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(offline) != 1 || offline[0] != a.ID {
		t.Fatalf("offline ids = %#v", offline)
	}
	local, err := st.GetAgent(ctx, localID)
	if err != nil {
		t.Fatal(err)
	}
	if !local.Online {
		t.Fatal("local agent must stay online")
	}
}

func containsAll(s string, parts ...string) bool {
	for _, p := range parts {
		if !strings.Contains(s, p) {
			return false
		}
	}
	return true
}
