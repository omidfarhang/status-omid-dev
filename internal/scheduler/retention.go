package scheduler

import (
	"context"
	"log"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/store"
)

const (
	// RetentionPruneInterval is how often the main results pruner runs.
	RetentionPruneInterval = time.Hour
)

// StartRetentionPruner deletes raw results older than the configured retention.
// defaultDays is used when the settings table has no valid retention_days.
// Blocks until ctx is cancelled.
func StartRetentionPruner(ctx context.Context, st *store.Store, defaultDays int) {
	run := func() {
		days := st.RetentionDays(ctx, defaultDays)
		cutoff := time.Now().UTC().AddDate(0, 0, -days)
		n, err := st.PruneResults(ctx, cutoff)
		if err != nil {
			log.Printf("retention pruner: %v", err)
			return
		}
		if n > 0 {
			log.Printf("retention pruner: deleted %d results older than %d days", n, days)
		}
	}

	run()

	ticker := time.NewTicker(RetentionPruneInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			run()
		}
	}
}
