package store_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/auth"
	"github.com/omidfarhang/status-omid-dev/internal/db"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

func TestCheckStatsLatencyPerLocationAndAverage(t *testing.T) {
	sqlDB, err := db.Open("sqlite://" + filepath.Join(t.TempDir(), "stats-latency.db"))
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
	remote, err := st.CreateAgent(ctx, store.CreateAgentInput{Name: "edge-b", ControlDirection: models.ControlDirectionAgentToMain})
	if err != nil {
		t.Fatal(err)
	}

	cfg, _ := json.Marshal(map[string]any{"host": "example.com", "port": 443, "warn_days": 30, "crit_days": 7})
	check, err := st.CreateCheck(ctx, store.CreateCheckInput{
		Name: "SSL multi", Type: models.CheckTypeSSL, Config: cfg,
		IntervalSec: 60, TimeoutMs: 500, FailThreshold: 1, AgentIDs: []int64{localID, remote.ID},
	})
	if err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 3, 15, 12, 0, 0, 0, time.UTC)
	// Same hour bucket: local warn (ok) 40ms, remote up 60ms → avg 50; local down ignored for avg.
	if _, err := st.InsertResult(ctx, store.InsertResultInput{
		ID: "loc-warn", CheckID: check.ID, AgentID: localID, OK: true, LatencyMs: 40,
		Message: "ssl_warn: 12 days remaining (expires 2030-01-01T00:00:00Z)", CheckedAt: now.Add(-50 * time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.InsertResult(ctx, store.InsertResultInput{
		ID: "rem-ok", CheckID: check.ID, AgentID: remote.ID, OK: true, LatencyMs: 60,
		Message: "ssl_ok: 90 days remaining (expires 2030-06-01T00:00:00Z)", CheckedAt: now.Add(-45 * time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.InsertResult(ctx, store.InsertResultInput{
		ID: "loc-down", CheckID: check.ID, AgentID: localID, OK: false, LatencyMs: 500,
		Message: "timeout", CheckedAt: now.Add(-20 * time.Minute),
	}); err != nil {
		t.Fatal(err)
	}

	// 24h uses hour buckets so the two ok samples (-50m / -45m) share a bucket; down is ok-excluded.
	stats, err := st.CheckStats(ctx, check.ID, now, store.CheckStatsOpts{Window: "24h"})
	if err != nil {
		t.Fatal(err)
	}
	if len(stats.Locations) != 2 {
		t.Fatalf("locations=%d want 2", len(stats.Locations))
	}
	byAgent := map[int64]models.CheckLocationStats{}
	for _, loc := range stats.Locations {
		byAgent[loc.AgentID] = loc
	}
	localLoc := byAgent[localID]
	remoteLoc := byAgent[remote.ID]
	if len(localLoc.Latency) != 2 {
		t.Fatalf("local latency samples=%d want 2 %#v", len(localLoc.Latency), localLoc.Latency)
	}
	if !strings.HasPrefix(localLoc.Latency[0].Message, "ssl_warn") {
		t.Fatalf("local first message=%q", localLoc.Latency[0].Message)
	}
	if localLoc.Latency[1].OK {
		t.Fatalf("local second sample should be down")
	}
	if len(remoteLoc.Latency) != 1 || remoteLoc.Latency[0].LatencyMs != 60 {
		t.Fatalf("remote latency=%#v", remoteLoc.Latency)
	}

	if len(stats.Latency) == 0 {
		t.Fatal("expected overall avg latency points")
	}
	// Only the shared hour with two ok samples should average to 50; down sample excluded.
	foundAvg50 := false
	for _, p := range stats.Latency {
		if p.LatencyMs == 50 && p.OK && p.AgentID == 0 && p.Message == "" {
			foundAvg50 = true
		}
		if !p.OK {
			t.Fatalf("avg series must be ok-only: %#v", p)
		}
	}
	if !foundAvg50 {
		t.Fatalf("expected avg latency 50 from 40+60 ok samples, got %#v", stats.Latency)
	}
	zone, err := time.LoadLocation("Asia/Tehran")
	if err != nil {
		t.Fatal(err)
	}
	local, err := st.CheckStats(ctx, check.ID, now, store.CheckStatsOpts{Window: "24h", Location: zone})
	if err != nil {
		t.Fatal(err)
	}
	if len(local.Latency) != 1 || !local.Latency[0].CheckedAt.Equal(now.Add(-90*time.Minute)) ||
		local.History[22].Bucket != "14:00" || local.History[22].ResultTotal != 2 || local.History[23].ResultTotal != 1 {
		t.Fatalf("misaligned half-hour offset: %#v %#v", local.Latency, local.History[22:])
	}
	if stats.RangeStart.IsZero() || stats.RangeEnd.IsZero() || !stats.RangeEnd.After(stats.RangeStart) {
		t.Fatalf("expected range_start/end, got %v → %v", stats.RangeStart, stats.RangeEnd)
	}
}

func TestCheckStatsLatencySamplesSpanLongWindow(t *testing.T) {
	sqlDB, err := db.Open("sqlite://" + filepath.Join(t.TempDir(), "stats-latency-span.db"))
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
	check, err := st.CreateCheck(ctx, store.CreateCheckInput{
		Name: "Long window", Type: models.CheckTypeHTTP,
		Config:      json.RawMessage(`{"url":"https://example.com"}`),
		IntervalSec: 60, TimeoutMs: 500, FailThreshold: 1, AgentIDs: []int64{localID},
	})
	if err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 3, 15, 12, 0, 0, 0, time.UTC)
	const samples = 2500
	for i := 0; i < samples; i++ {
		if _, err := st.InsertResult(ctx, store.InsertResultInput{
			ID:        "span-" + strconv.Itoa(i),
			CheckID:   check.ID,
			AgentID:   localID,
			OK:        true,
			LatencyMs: 10 + i%50,
			CheckedAt: now.Add(-time.Duration(samples-1-i) * time.Minute),
		}); err != nil {
			t.Fatal(err)
		}
	}

	stats, err := st.CheckStats(ctx, check.ID, now, store.CheckStatsOpts{Window: "7d"})
	if err != nil {
		t.Fatal(err)
	}
	if len(stats.Locations) != 1 {
		t.Fatalf("locations=%d want 1", len(stats.Locations))
	}
	lat := stats.Locations[0].Latency
	if len(lat) == 0 || len(lat) > 2000 {
		t.Fatalf("sampled latency points=%d, want 1..2000", len(lat))
	}
	if last := lat[len(lat)-1].CheckedAt; last.Before(now.Add(-2 * time.Minute)) {
		t.Fatalf("last latency sample=%v, want near %v (series must span the whole window)", last, now)
	}
}
