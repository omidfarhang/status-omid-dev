package runner

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/omidfarhang/status-omid-dev/agent/store"
	"github.com/omidfarhang/status-omid-dev/internal/models"
)

func TestTickPersistsResultAndReschedules(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	check := models.Check{
		ID:          9,
		Name:        "closed-tcp",
		Type:        models.CheckTypeTCP,
		ConfigJSON:  `{"host":"127.0.0.1","port":9}`,
		IntervalSec: 60,
		TimeoutMs:   300,
		Retries:     0,
		CreatedAt:   time.Now().UTC(),
	}
	if err := st.ApplySnapshot(ctx, 1, []models.Check{check}, models.DefaultAgentStatusPageConfig(), nil); err != nil {
		t.Fatal(err)
	}

	r := New(st)
	var after atomic.Int32
	r.AfterResult = func() { after.Add(1) }
	r.reload(ctx)

	now := time.Now()
	r.tick(ctx, now)

	pending, err := st.ListPending(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 1 {
		t.Fatalf("pending=%#v", pending)
	}
	if pending[0].CheckID != 9 || pending[0].OK {
		t.Fatalf("result=%#v", pending[0])
	}
	if after.Load() != 1 {
		t.Fatalf("AfterResult hits=%d", after.Load())
	}

	r.mu.Lock()
	next := r.nextDue[9]
	r.mu.Unlock()
	if !next.After(now.Add(50 * time.Second)) {
		t.Fatalf("nextDue=%v want ~60s later", next)
	}

	// Not due yet — no second probe.
	r.tick(ctx, now.Add(time.Second))
	pending, err = st.ListPending(ctx, 10)
	if err != nil || len(pending) != 1 {
		t.Fatalf("second tick pending=%#v err=%v", pending, err)
	}
	if after.Load() != 1 {
		t.Fatalf("unexpected second AfterResult hits=%d", after.Load())
	}
}

func TestReloadDropsRemovedChecks(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	checks := []models.Check{
		{ID: 1, Name: "a", Type: models.CheckTypeTCP, ConfigJSON: `{"host":"127.0.0.1","port":9}`, IntervalSec: 30, TimeoutMs: 200},
		{ID: 2, Name: "b", Type: models.CheckTypeTCP, ConfigJSON: `{"host":"127.0.0.1","port":9}`, IntervalSec: 30, TimeoutMs: 200},
	}
	if err := st.ApplySnapshot(ctx, 1, checks, models.DefaultAgentStatusPageConfig(), nil); err != nil {
		t.Fatal(err)
	}

	r := New(st)
	r.reload(ctx)
	r.mu.Lock()
	if len(r.nextDue) != 2 {
		t.Fatalf("nextDue size=%d", len(r.nextDue))
	}
	r.mu.Unlock()

	if err := st.ApplySnapshot(ctx, 2, checks[:1], models.DefaultAgentStatusPageConfig(), nil); err != nil {
		t.Fatal(err)
	}
	r.reload(ctx)

	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.nextDue) != 1 {
		t.Fatalf("nextDue after drop=%#v", r.nextDue)
	}
	if _, ok := r.nextDue[1]; !ok {
		t.Fatalf("missing check 1: %#v", r.nextDue)
	}
	if _, ok := r.nextDue[2]; ok {
		t.Fatal("check 2 should be removed")
	}
}

func TestWakeReloadsAssignments(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	r := New(st)
	done := make(chan struct{})
	go func() {
		r.Start(ctx)
		close(done)
	}()

	if err := st.ApplySnapshot(ctx, 1, []models.Check{{
		ID: 5, Name: "late", Type: models.CheckTypeTCP,
		ConfigJSON: `{"host":"127.0.0.1","port":9}`, IntervalSec: 60, TimeoutMs: 200,
	}}, models.DefaultAgentStatusPageConfig(), nil); err != nil {
		t.Fatal(err)
	}
	r.Wake()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		r.mu.Lock()
		_, ok := r.nextDue[5]
		r.mu.Unlock()
		if ok {
			cancel()
			<-done
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	<-done
	t.Fatal("Wake did not load check 5")
}
