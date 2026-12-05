package store_test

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

func newMaintStore(t *testing.T) *store.Store {
	t.Helper()
	d, err := db.Open("sqlite://" + filepath.Join(t.TempDir(), "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	st := &store.Store{DB: d}
	if err := auth.EnsureLocalAgent(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestMaintenanceWindowOneShotActive(t *testing.T) {
	st := newMaintStore(t)
	ctx := context.Background()
	agentID, _ := st.LocalAgentID(ctx)
	c, err := st.CreateCheck(ctx, store.CreateCheckInput{
		Name: "c1", Type: models.CheckTypeHTTP,
		Config: []byte(`{"url":"http://127.0.0.1:9"}`),
		IntervalSec: 60, TimeoutMs: 1000, FailThreshold: 1, AgentIDs: []int64{agentID},
	})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	w, err := st.CreateMaintenanceWindow(ctx, store.CreateMaintenanceWindowInput{
		Title: "Patch", StartsAt: now.Add(-time.Hour), EndsAt: now.Add(time.Hour),
		Timezone: "UTC", Enabled: true, CheckIDs: []int64{c.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !store.WindowIsActive(*w, now) {
		t.Fatal("expected active")
	}
	ok, err := st.IsCheckInMaintenanceWindow(ctx, c.ID, now)
	if err != nil || !ok {
		t.Fatalf("in window: %v %v", ok, err)
	}
	muted, err := st.IsCheckMuted(ctx, c.ID, now)
	if err != nil || !muted {
		t.Fatalf("muted via window: %v %v", muted, err)
	}
	ok, err = st.IsCheckInMaintenanceWindow(ctx, c.ID, now.Add(2*time.Hour))
	if err != nil || ok {
		t.Fatalf("should leave window: %v %v", ok, err)
	}
}

func TestMaintenanceWindowGlobalAppliesToAll(t *testing.T) {
	st := newMaintStore(t)
	ctx := context.Background()
	agentID, _ := st.LocalAgentID(ctx)
	c, err := st.CreateCheck(ctx, store.CreateCheckInput{
		Name: "c1", Type: models.CheckTypeHTTP,
		Config: []byte(`{"url":"http://127.0.0.1:9"}`),
		IntervalSec: 60, TimeoutMs: 1000, FailThreshold: 1, AgentIDs: []int64{agentID},
	})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	_, err = st.CreateMaintenanceWindow(ctx, store.CreateMaintenanceWindowInput{
		Title: "Global", StartsAt: now.Add(-time.Minute), EndsAt: now.Add(time.Hour),
		Timezone: "UTC", Enabled: true, CheckIDs: nil,
	})
	if err != nil {
		t.Fatal(err)
	}
	ok, err := st.IsCheckInMaintenanceWindow(ctx, c.ID, now)
	if err != nil || !ok {
		t.Fatalf("global window: %v %v", ok, err)
	}
}

func TestMaintenanceWindowDailyRecurrence(t *testing.T) {
	st := newMaintStore(t)
	ctx := context.Background()
	agentID, _ := st.LocalAgentID(ctx)
	c, err := st.CreateCheck(ctx, store.CreateCheckInput{
		Name: "c1", Type: models.CheckTypeHTTP,
		Config: []byte(`{"url":"http://127.0.0.1:9"}`),
		IntervalSec: 60, TimeoutMs: 1000, FailThreshold: 1, AgentIDs: []int64{agentID},
	})
	if err != nil {
		t.Fatal(err)
	}
	// First occurrence: June 1 02:00–03:00 UTC; daily thereafter.
	starts := time.Date(2026, 6, 1, 2, 0, 0, 0, time.UTC)
	ends := starts.Add(time.Hour)
	_, err = st.CreateMaintenanceWindow(ctx, store.CreateMaintenanceWindowInput{
		Title: "Nightly", StartsAt: starts, EndsAt: ends,
		Timezone: "UTC", Recurrence: models.RecurrenceDaily, Enabled: true, CheckIDs: []int64{c.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	mid := time.Date(2026, 6, 10, 2, 30, 0, 0, time.UTC)
	ok, err := st.IsCheckInMaintenanceWindow(ctx, c.ID, mid)
	if err != nil || !ok {
		t.Fatalf("daily occurrence: %v %v", ok, err)
	}
	outside := time.Date(2026, 6, 10, 4, 0, 0, 0, time.UTC)
	ok, err = st.IsCheckInMaintenanceWindow(ctx, c.ID, outside)
	if err != nil || ok {
		t.Fatalf("outside daily: %v %v", ok, err)
	}
}

func TestMaintenanceWindowCRUD(t *testing.T) {
	st := newMaintStore(t)
	ctx := context.Background()
	now := time.Now().UTC()
	w, err := st.CreateMaintenanceWindow(ctx, store.CreateMaintenanceWindowInput{
		Title: "T", StartsAt: now.Add(time.Hour), EndsAt: now.Add(2 * time.Hour),
		Timezone: "America/New_York", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	list, _, err := st.ListMaintenanceWindows(ctx, store.ListMaintenanceWindowsFilter{})
	if err != nil || len(list) != 1 {
		t.Fatalf("list: %v %#v", err, list)
	}
	w2, err := st.UpdateMaintenanceWindow(ctx, w.ID, store.UpdateMaintenanceWindowInput{
		Title: "T2", StartsAt: w.StartsAt, EndsAt: w.EndsAt, Timezone: "UTC", Enabled: false,
	})
	if err != nil || w2.Title != "T2" || w2.Enabled {
		t.Fatalf("update: %#v %v", w2, err)
	}
	if err := st.DeleteMaintenanceWindow(ctx, w.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetMaintenanceWindow(ctx, w.ID); err != store.ErrNotFound {
		t.Fatalf("want not found, got %v", err)
	}
}
