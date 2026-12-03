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

func TestSweepOfflineSoleAssigneeUnknown(t *testing.T) {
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
	eng := &Engine{Store: st}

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
}
