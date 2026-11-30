package localagent

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/probes"
	"github.com/omidfarhang/status-omid-dev/internal/scheduler"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

// Agent runs checks assigned to the built-in local agent.
type Agent struct {
	Store     *store.Store
	Scheduler *scheduler.Engine

	mu       sync.Mutex
	agentID  int64
	nextDue  map[int64]time.Time
	wake     chan struct{}
}

// New creates a local agent. Call Start in a goroutine.
func New(st *store.Store, eng *scheduler.Engine) *Agent {
	a := &Agent{
		Store:     st,
		Scheduler: eng,
		nextDue:   map[int64]time.Time{},
		wake:      make(chan struct{}, 1),
	}
	eng.OnChange(a.Wake)
	return a
}

// Wake asks the loop to reload assignments soon.
func (a *Agent) Wake() {
	select {
	case a.wake <- struct{}{}:
	default:
	}
}

// Start runs until ctx is cancelled.
func (a *Agent) Start(ctx context.Context) {
	id, err := a.Store.LocalAgentID(ctx)
	if err != nil {
		log.Printf("localagent: resolve local agent: %v", err)
		return
	}
	a.mu.Lock()
	a.agentID = id
	a.mu.Unlock()

	// Keep local agent marked online.
	_, _ = a.Store.DB.ExecContext(ctx, `
		UPDATE agents SET online = 1, last_seen = ?, version = 'builtin' WHERE id = ?
	`, time.Now().UTC().Format(time.RFC3339Nano), id)

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	a.reload(ctx)

	for {
		select {
		case <-ctx.Done():
			return
		case <-a.wake:
			a.reload(ctx)
		case now := <-ticker.C:
			a.tick(ctx, now)
		}
	}
}

func (a *Agent) reload(ctx context.Context) {
	a.mu.Lock()
	agentID := a.agentID
	a.mu.Unlock()
	if agentID == 0 {
		return
	}

	checks, err := a.Store.ListAssignedChecksForAgent(ctx, agentID)
	if err != nil {
		log.Printf("localagent: list checks: %v", err)
		return
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	seen := map[int64]struct{}{}
	now := time.Now()
	for _, c := range checks {
		seen[c.ID] = struct{}{}
		if _, ok := a.nextDue[c.ID]; !ok {
			// Run soon after assignment.
			a.nextDue[c.ID] = now
		}
	}
	for id := range a.nextDue {
		if _, ok := seen[id]; !ok {
			delete(a.nextDue, id)
		}
	}
}

func (a *Agent) tick(ctx context.Context, now time.Time) {
	a.mu.Lock()
	agentID := a.agentID
	dueIDs := make([]int64, 0)
	for id, due := range a.nextDue {
		if !due.After(now) {
			dueIDs = append(dueIDs, id)
		}
	}
	a.mu.Unlock()

	if agentID == 0 || len(dueIDs) == 0 {
		return
	}

	for _, checkID := range dueIDs {
		c, err := a.Store.GetCheck(ctx, checkID)
		if err != nil {
			continue
		}
		a.runOne(ctx, agentID, c)
		interval := time.Duration(c.IntervalSec) * time.Second
		if interval < 5*time.Second {
			interval = 5 * time.Second
		}
		a.mu.Lock()
		a.nextDue[checkID] = time.Now().Add(interval)
		a.mu.Unlock()
	}

	// Heartbeat
	_, _ = a.Store.DB.ExecContext(ctx, `
		UPDATE agents SET online = 1, last_seen = ? WHERE id = ?
	`, time.Now().UTC().Format(time.RFC3339Nano), agentID)
}

func (a *Agent) runOne(ctx context.Context, agentID int64, c *models.Check) {
	check := *c
	if enriched, err := a.Store.EnrichCheckForExecution(ctx, check); err != nil {
		msg := err.Error()
		_ = a.Scheduler.IngestOutcome(ctx, c.ID, agentID, false, 0, msg, time.Now().UTC())
		return
	} else {
		check = enriched
	}
	out := probes.Run(ctx, check.Type, check.ConfigJSON, check.TimeoutMs, check.Retries)
	if err := a.Scheduler.IngestOutcome(ctx, check.ID, agentID, out.OK, out.LatencyMs, out.Message, time.Now().UTC()); err != nil {
		log.Printf("localagent: ingest check %d: %v", check.ID, err)
	}
}
