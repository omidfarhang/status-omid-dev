package ha_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/db"
	"github.com/omidfarhang/status-omid-dev/internal/ha"
)

func TestValidateForDB_SQLiteRejectedWhenHA(t *testing.T) {
	err := ha.ValidateForDB(ha.Options{Enabled: true}, db.SQLite)
	if err == nil {
		t.Fatal("expected error for HA + SQLite")
	}
	if err := ha.ValidateForDB(ha.Options{Enabled: false}, db.SQLite); err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	if err := ha.ValidateForDB(ha.Options{Enabled: true}, db.Postgres); err != nil {
		t.Fatalf("unexpected: %v", err)
	}
}

func TestResolveInstanceID(t *testing.T) {
	if got := ha.ResolveInstanceID("  node-a  "); got != "node-a" {
		t.Fatalf("got %q", got)
	}
	if got := ha.ResolveInstanceID(""); got == "" {
		t.Fatal("expected non-empty fallback")
	}
}

func TestTrackerSnapshot_SingleNode(t *testing.T) {
	tr := ha.NewTracker(ha.Options{Enabled: false, InstanceID: "solo"}, db.SQLite)
	st := tr.Snapshot()
	if !st.Leader || st.Enabled || st.InstanceID != "solo" || st.Dialect != "sqlite" {
		t.Fatalf("snapshot = %+v", st)
	}
}

func TestRunLeader_AlwaysLeadsWithoutHA(t *testing.T) {
	path := filepath.Join(t.TempDir(), "status.db")
	d, err := db.Open("sqlite://" + path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	tr := ha.NewTracker(ha.Options{Enabled: false, InstanceID: "t"}, d.Dialect)
	led := make(chan struct{}, 1)
	go ha.RunLeader(ctx, d, ha.Options{Enabled: false}, tr, func(leadCtx context.Context) {
		led <- struct{}{}
		<-leadCtx.Done()
	})

	select {
	case <-led:
	case <-time.After(2 * time.Second):
		t.Fatal("leader callback not invoked")
	}
	if !tr.IsLeader() {
		t.Fatal("expected leader")
	}
	cancel()
}

func TestConfigBus_NoopWhenDisabled(t *testing.T) {
	path := filepath.Join(t.TempDir(), "status.db")
	d, err := db.Open("sqlite://" + path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	bus := ha.NewConfigBus(d, "", "x", false)
	called := false
	bus.OnConfigChange(func() { called = true })
	bus.PublishConfigChange(context.Background())
	if called {
		t.Fatal("disabled bus should not fire on publish")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	bus.Listen(ctx) // should return when ctx done
}
