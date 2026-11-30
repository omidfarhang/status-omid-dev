package ha_test

import (
	"context"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/db"
	"github.com/omidfarhang/status-omid-dev/internal/ha"
)

func TestRunLeader_PostgresElection(t *testing.T) {
	dsn := os.Getenv("STATUS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set STATUS_TEST_DATABASE_URL to run Postgres HA election test")
	}

	d1, err := db.Open(dsn)
	if err != nil {
		t.Fatalf("open 1: %v", err)
	}
	defer d1.Close()
	d2, err := db.Open(dsn)
	if err != nil {
		t.Fatalf("open 2: %v", err)
	}
	defer d2.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	opts := ha.Options{Enabled: true, ElectionInterval: time.Second}
	tr1 := ha.NewTracker(ha.Options{Enabled: true, InstanceID: "a"}, db.Postgres)
	tr2 := ha.NewTracker(ha.Options{Enabled: true, InstanceID: "b"}, db.Postgres)

	var lead1, lead2 atomic.Int32
	go ha.RunLeader(ctx, d1, opts, tr1, func(leadCtx context.Context) {
		lead1.Add(1)
		<-leadCtx.Done()
		lead1.Add(-1)
	})
	go ha.RunLeader(ctx, d2, opts, tr2, func(leadCtx context.Context) {
		lead2.Add(1)
		<-leadCtx.Done()
		lead2.Add(-1)
	})

	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		a, b := lead1.Load(), lead2.Load()
		if a+b == 1 {
			// Exactly one leader.
			cancel()
			time.Sleep(500 * time.Millisecond)
			return
		}
		if a+b > 1 {
			t.Fatalf("two leaders at once: a=%d b=%d", a, b)
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("no single leader within timeout (a=%d b=%d)", lead1.Load(), lead2.Load())
}
