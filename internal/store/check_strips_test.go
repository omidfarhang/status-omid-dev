package store

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/auth"
	"github.com/omidfarhang/status-omid-dev/internal/db"
	"github.com/omidfarhang/status-omid-dev/internal/models"
)

func TestStripStatusFromAgg(t *testing.T) {
	cases := []struct {
		name string
		a    *histAgg
		want string
	}{
		{name: "nil", want: models.DayNoData},
		{name: "empty", a: &histAgg{}, want: models.DayNoData},
		{
			name: "all up",
			a: &histAgg{total: 2, ok: 2, agents: map[int64]*agentHistAgg{
				1: {total: 1, ok: 1},
				2: {total: 1, ok: 1},
			}},
			want: models.DayOperational,
		},
		{
			name: "mixed agents",
			a: &histAgg{total: 2, ok: 1, agents: map[int64]*agentHistAgg{
				1: {total: 1, ok: 1},
				2: {total: 1, ok: 0},
			}},
			want: models.DayDegraded,
		},
		{
			name: "all down",
			a: &histAgg{total: 2, ok: 0, agents: map[int64]*agentHistAgg{
				1: {total: 1, ok: 0},
				2: {total: 1, ok: 0},
			}},
			want: models.DayIncident,
		},
		{
			name: "single agent fail",
			a: &histAgg{total: 1, ok: 0, agents: map[int64]*agentHistAgg{
				1: {total: 1, ok: 0},
			}},
			want: models.DayIncident,
		},
		{
			name: "incident only",
			a:    &histAgg{incidents: 1},
			want: models.DayIncident,
		},
	}
	for _, tc := range cases {
		if got := stripStatusFromAgg(tc.a); got != tc.want {
			t.Fatalf("%s: got %q want %q", tc.name, got, tc.want)
		}
	}
}

func TestAttachCheckStatusStripsAgentConsensus(t *testing.T) {
	sqlDB, err := db.Open("sqlite://" + filepath.Join(t.TempDir(), "strip.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	ctx := context.Background()
	if err := auth.EnsureLocalAgent(ctx, sqlDB); err != nil {
		t.Fatal(err)
	}
	st := &Store{DB: sqlDB}

	localID, err := st.LocalAgentID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	remote, err := st.CreateAgent(ctx, CreateAgentInput{Name: "remote", ControlDirection: models.ControlDirectionAgentToMain})
	if err != nil {
		t.Fatal(err)
	}

	cfg, _ := json.Marshal(map[string]any{"url": "http://127.0.0.1:9", "expected_status": 200})
	check, err := st.CreateCheck(ctx, CreateCheckInput{
		Name: "multi", Type: models.CheckTypeHTTP, Config: cfg,
		IntervalSec: 60, TimeoutMs: 500, FailThreshold: 1,
		AgentIDs: []int64{localID, remote.ID},
	})
	if err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 3, 15, 12, 0, 0, 0, time.UTC)
	bucket := now.Add(-2 * time.Minute)
	if _, err := st.InsertResult(ctx, InsertResultInput{
		ID: "ok-local", CheckID: check.ID, AgentID: localID, OK: true, LatencyMs: 10, CheckedAt: bucket,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.InsertResult(ctx, InsertResultInput{
		ID: "fail-remote", CheckID: check.ID, AgentID: remote.ID, OK: false, Message: "down", CheckedAt: bucket,
	}); err != nil {
		t.Fatal(err)
	}

	out, _, err := st.AttachCheckStatusStrips(ctx, []models.Check{*check}, CheckListWindow60m, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 {
		t.Fatalf("checks=%d", len(out))
	}
	key := bucketKey(truncateBucket(bucket, models.StatusInterval1m), models.StatusInterval1m)
	found := false
	for _, cell := range out[0].StatusStrip {
		if cell.Date == key {
			found = true
			if cell.Status != models.DayDegraded {
				t.Fatalf("status=%q want %q (cell=%#v)", cell.Status, models.DayDegraded, cell)
			}
		}
	}
	if !found {
		t.Fatalf("missing bucket %s in %#v", key, out[0].StatusStrip)
	}
}

func TestResolveCheckListStrip(t *testing.T) {
	now := time.Date(2026, 3, 15, 12, 34, 56, 0, time.UTC)

	cases := []struct {
		in       string
		wantWin  string
		wantIv   string
		wantCells int
	}{
		{"", "60m", models.StatusInterval1m, 60},
		{"60m", "60m", models.StatusInterval1m, 60},
		{"nope", "60m", models.StatusInterval1m, 60},
		{"6h", "6h", models.StatusInterval15m, 24},
		{"24h", "24h", models.StatusInterval1h, 24},
		{"7d", "7d", models.StatusInterval6h, 28},
		{"30d", "30d", models.StatusInterval1d, 30},
	}
	for _, tc := range cases {
		iv, win, start, end := ResolveCheckListStrip(tc.in, now)
		if iv != tc.wantIv || win != tc.wantWin {
			t.Fatalf("ResolveCheckListStrip(%q) = %q,%q want %q,%q", tc.in, iv, win, tc.wantIv, tc.wantWin)
		}
		cells := emptyHistoryStrip(iv, start, end)
		if len(cells) != tc.wantCells {
			t.Fatalf("window %q cells=%d want %d (start=%v end=%v)", win, len(cells), tc.wantCells, start, end)
		}
	}
}
