package scheduler

import (
	"context"
	"log"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/store"
)

const (
	// OfflineGrace is how long after last_seen a remote agent may stay online.
	OfflineGrace = 60 * time.Second
	// OfflineSweepInterval is how often the sweeper runs.
	OfflineSweepInterval = 15 * time.Second
)

// StartOfflineSweeper marks stale remote agents offline and re-rolls up affected checks.
// Blocks until ctx is cancelled.
func StartOfflineSweeper(ctx context.Context, st *store.Store, eng *Engine) {
	ticker := time.NewTicker(OfflineSweepInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			sweepOffline(ctx, st, eng)
		}
	}
}

func sweepOffline(ctx context.Context, st *store.Store, eng *Engine) {
	now := time.Now().UTC()
	before := now.Add(-OfflineGrace)

	// Expire mutes and re-roll up those checks so they leave maintenance.
	mutedIDs, err := st.ClearExpiredMutes(ctx, now)
	if err != nil {
		log.Printf("offline sweeper: clear expired mutes: %v", err)
	} else {
		for _, checkID := range mutedIDs {
			if err := eng.ReevaluateCheck(ctx, checkID); err != nil {
				log.Printf("offline sweeper: reevaluate muted check %d: %v", checkID, err)
			}
		}
	}

	// Enter/leave scheduled maintenance windows (auto mute without per-check end times).
	windowCheckIDs, err := st.ListCheckIDsForMaintenanceReeval(ctx, now)
	if err != nil {
		log.Printf("offline sweeper: maintenance windows: %v", err)
	} else {
		for _, checkID := range windowCheckIDs {
			if err := eng.ReevaluateCheck(ctx, checkID); err != nil {
				log.Printf("offline sweeper: reevaluate maintenance check %d: %v", checkID, err)
			}
		}
	}

	ids, err := st.MarkAgentsOffline(ctx, before)
	if err != nil {
		log.Printf("offline sweeper: mark offline: %v", err)
		return
	}
	if len(ids) == 0 {
		return
	}

	checkIDs, err := st.ListCheckIDsAssignedToAgents(ctx, ids)
	if err != nil {
		log.Printf("offline sweeper: list checks: %v", err)
		return
	}
	for _, checkID := range checkIDs {
		if err := eng.ReevaluateCheck(ctx, checkID); err != nil {
			log.Printf("offline sweeper: reevaluate check %d: %v", checkID, err)
		}
	}
}
