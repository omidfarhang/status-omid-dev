package store_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/omidfarhang/status-omid-dev/agent/store"
	"github.com/omidfarhang/status-omid-dev/internal/models"
)

func TestPendingAckPrune(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	checks := []models.Check{{
		ID:          1,
		Name:        "tcp",
		Type:        models.CheckTypeTCP,
		ConfigJSON:  `{"host":"127.0.0.1","port":9}`,
		IntervalSec: 30,
		TimeoutMs:   1000,
		CreatedAt:   time.Now().UTC(),
	}}
	if err := st.ApplySnapshot(ctx, 3, checks, models.DefaultAgentStatusPageConfig(), nil); err != nil {
		t.Fatal(err)
	}
	ver, err := st.ConfigVersion(ctx)
	if err != nil || ver != 3 {
		t.Fatalf("version=%d err=%v", ver, err)
	}
	got, err := st.ListChecks(ctx)
	if err != nil || len(got) != 1 || got[0].ID != 1 {
		t.Fatalf("checks=%#v err=%v", got, err)
	}

	old := time.Now().UTC().Add(-48 * time.Hour)
	if err := st.InsertResult(ctx, store.Result{
		ID: "r1", CheckID: 1, OK: true, LatencyMs: 1, Message: "ok", CheckedAt: old,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.InsertResult(ctx, store.Result{
		ID: "r2", CheckID: 1, OK: false, LatencyMs: 2, Message: "fail", CheckedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}

	pending, err := st.ListPending(ctx, 10)
	if err != nil || len(pending) != 2 {
		t.Fatalf("pending=%#v err=%v", pending, err)
	}
	if pending[0].ID != "r1" {
		t.Fatalf("want chronological r1 first, got %s", pending[0].ID)
	}

	if err := st.MarkAcked(ctx, []string{"r1", "r2"}); err != nil {
		t.Fatal(err)
	}
	pending, err = st.ListPending(ctx, 10)
	if err != nil || len(pending) != 0 {
		t.Fatalf("after ack pending=%#v err=%v", pending, err)
	}

	n, err := st.PruneAcked(ctx, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("pruned=%d want 1 (only old acked)", n)
	}

	// Fresh acked row remains.
	var left int
	if err := st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM results`).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 1 {
		t.Fatalf("rows left=%d want 1", left)
	}
}

func TestPruneStalePending(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	old := time.Now().UTC().Add(-48 * time.Hour)
	if err := st.InsertResult(ctx, store.Result{
		ID: "old-pending", CheckID: 1, OK: false, Message: "x", CheckedAt: old,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.InsertResult(ctx, store.Result{
		ID: "fresh-pending", CheckID: 1, OK: true, Message: "ok", CheckedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}

	n, err := st.PruneStalePending(ctx, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("pruned=%d want 1", n)
	}
	pending, err := st.ListPending(ctx, 10)
	if err != nil || len(pending) != 1 || pending[0].ID != "fresh-pending" {
		t.Fatalf("pending=%#v err=%v", pending, err)
	}
}

func TestOpenCreatesDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested", "data")
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	_ = st.Close()
}

func TestParseRetention(t *testing.T) {
	if d := store.ParseRetention(""); d != store.DefaultRetention {
		t.Fatalf("empty = %s", d)
	}
	if d := store.ParseRetention("12h"); d != store.MinRetention {
		t.Fatalf("below min = %s", d)
	}
	if d := store.ParseRetention("48h"); d != 48*time.Hour {
		t.Fatalf("48h = %s", d)
	}
	if d := store.ParseRetention("nope"); d != store.DefaultRetention {
		t.Fatalf("invalid = %s", d)
	}
}
