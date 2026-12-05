package store_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/omidfarhang/status-omid-dev/internal/auth"
	"github.com/omidfarhang/status-omid-dev/internal/db"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

func TestListChecksPaginationAndTeamACL(t *testing.T) {
	sqlDB, err := db.Open("sqlite://" + filepath.Join(t.TempDir(), "page.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	ctx := context.Background()
	if err := auth.EnsureLocalAgent(ctx, sqlDB); err != nil {
		t.Fatal(err)
	}
	st := &store.Store{DB: sqlDB}
	authSt := &auth.Store{DB: sqlDB}

	team, err := authSt.CreateTeam(ctx, "alpha", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	localID, err := st.LocalAgentID(ctx)
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"a", "b", "c"} {
		cfg := []byte(`{"url":"http://127.0.0.1:9","expected_status":200}`)
		_, err := st.CreateCheck(ctx, store.CreateCheckInput{
			Name: name, Type: models.CheckTypeHTTP, Config: cfg,
			IntervalSec: 60, TimeoutMs: 500, FailThreshold: 1, AgentIDs: []int64{localID},
			TeamID: &team.ID,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err = st.CreateCheck(ctx, store.CreateCheckInput{
		Name: "other", Type: models.CheckTypeHTTP, Config: []byte(`{"url":"http://127.0.0.1:9","expected_status":200}`),
		IntervalSec: 60, TimeoutMs: 500, FailThreshold: 1, AgentIDs: []int64{localID},
	})
	if err != nil {
		t.Fatal(err)
	}

	page1, total, err := st.ListChecks(ctx, store.ListChecksFilter{Limit: 2, Offset: 0})
	if err != nil {
		t.Fatal(err)
	}
	if total != 4 || len(page1) != 2 {
		t.Fatalf("page1 total=%d len=%d", total, len(page1))
	}
	page2, total2, err := st.ListChecks(ctx, store.ListChecksFilter{Limit: 2, Offset: 2})
	if err != nil {
		t.Fatal(err)
	}
	if total2 != 4 || len(page2) != 2 {
		t.Fatalf("page2 total=%d len=%d", total2, len(page2))
	}

	scoped, scopedTotal, err := st.ListChecks(ctx, store.ListChecksFilter{
		Limit: 10, ApplyTeamACL: true, TeamIDs: []int64{team.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	if scopedTotal != 4 { // unowned + team
		t.Fatalf("acl total=%d want 4 (3 team + 1 unowned)", scopedTotal)
	}
	if len(scoped) != 4 {
		t.Fatalf("acl items=%d", len(scoped))
	}

	empty, emptyTotal, err := st.ListChecks(ctx, store.ListChecksFilter{
		ApplyTeamACL: true, TeamIDs: []int64{999},
	})
	if err != nil {
		t.Fatal(err)
	}
	if emptyTotal != 1 || len(empty) != 1 || empty[0].Name != "other" {
		t.Fatalf("unowned-only: total=%d items=%#v", emptyTotal, empty)
	}
}
