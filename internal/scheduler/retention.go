package scheduler

import (
	"context"
	"log"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

const (
	// RetentionPruneInterval is how often the main retention pruner runs.
	RetentionPruneInterval = time.Hour
)

// StartRetentionPruner deletes raw results, alert_events, and resolved incidents
// older than the configured retention. defaultDays is used when the settings
// table has no valid retention_days. Blocks until ctx is cancelled.
func StartRetentionPruner(ctx context.Context, st *store.Store, defaultDays int) {
	run := func() {
		if err := st.PruneAgentHealthHistory(ctx, time.Now().Add(-models.AgentHealthHistoryRetention)); err != nil {
			log.Printf("retention pruner: agent health history: %v", err)
		}
		days := st.RetentionDays(ctx, defaultDays)
		cutoff := time.Now().UTC().AddDate(0, 0, -days)

		if n, err := st.PruneResults(ctx, cutoff); err != nil {
			log.Printf("retention pruner: results: %v", err)
		} else if n > 0 {
			log.Printf("retention pruner: deleted %d results older than %d days", n, days)
		}

		if n, err := st.PruneAlertEvents(ctx, cutoff); err != nil {
			log.Printf("retention pruner: alert_events: %v", err)
		} else if n > 0 {
			log.Printf("retention pruner: deleted %d alert_events older than %d days", n, days)
		}

		if n, err := st.PruneResolvedIncidents(ctx, cutoff); err != nil {
			log.Printf("retention pruner: incidents: %v", err)
		} else if n > 0 {
			log.Printf("retention pruner: deleted %d resolved incidents older than %d days", n, days)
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
