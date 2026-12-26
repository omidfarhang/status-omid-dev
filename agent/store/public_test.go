package store

import (
	"context"
	"testing"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
)

func TestPublicStripThreeMinuteBuckets(t *testing.T) {
	db, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()
	start := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	for _, result := range []Result{
		{ID: "before", CheckID: 1, CheckedAt: start.Add(2 * time.Minute), OK: true},
		{ID: "boundary", CheckID: 1, CheckedAt: start.Add(3 * time.Minute), OK: false},
	} {
		if err := db.InsertResult(ctx, result); err != nil {
			t.Fatal(err)
		}
	}
	cells, err := db.historyStrip(ctx, 1, models.StatusInterval3m, start, start.Add(3*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(cells) != 60 || cells[0].Status != models.DayOperational || cells[1].Status != models.DayIncident {
		t.Fatalf("unexpected three-minute history: %+v", cells)
	}
}
