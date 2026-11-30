package runner

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/omidfarhang/status-omid-dev/agent/store"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/probes"
)

// Runner schedules probes from the local assigned-check cache.
type Runner struct {
	Store *store.Store

	// AfterResult is called after a result is persisted locally (e.g. client.NotifyPending).
	AfterResult func()

	mu      sync.Mutex
	nextDue map[int64]time.Time
	wake    chan struct{}
}

// New creates a runner. Call Start in a goroutine.
func New(st *store.Store) *Runner {
	return &Runner{
		Store:   st,
		nextDue: map[int64]time.Time{},
		wake:    make(chan struct{}, 1),
	}
}

// Wake asks the loop to reload assignments from the local store.
func (r *Runner) Wake() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

// Start runs until ctx is cancelled.
func (r *Runner) Start(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	r.reload(ctx)

	for {
		select {
		case <-ctx.Done():
			return
		case <-r.wake:
			r.reload(ctx)
		case now := <-ticker.C:
			r.tick(ctx, now)
		}
	}
}

func (r *Runner) reload(ctx context.Context) {
	checks, err := r.Store.ListChecks(ctx)
	if err != nil {
		log.Printf("agent runner: list checks: %v", err)
		return
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	seen := map[int64]struct{}{}
	now := time.Now()
	for _, c := range checks {
		seen[c.ID] = struct{}{}
		if _, ok := r.nextDue[c.ID]; !ok {
			r.nextDue[c.ID] = now
		}
	}
	for id := range r.nextDue {
		if _, ok := seen[id]; !ok {
			delete(r.nextDue, id)
		}
	}
}

func (r *Runner) tick(ctx context.Context, now time.Time) {
	r.mu.Lock()
	dueIDs := make([]int64, 0)
	for id, due := range r.nextDue {
		if !due.After(now) {
			dueIDs = append(dueIDs, id)
		}
	}
	r.mu.Unlock()

	if len(dueIDs) == 0 {
		return
	}

	checks, err := r.Store.ListChecks(ctx)
	if err != nil {
		log.Printf("agent runner: list checks: %v", err)
		return
	}
	byID := make(map[int64]models.Check, len(checks))
	for _, c := range checks {
		byID[c.ID] = c
	}

	for _, checkID := range dueIDs {
		c, ok := byID[checkID]
		if !ok {
			r.mu.Lock()
			delete(r.nextDue, checkID)
			r.mu.Unlock()
			continue
		}
		r.runOne(ctx, c)
		interval := time.Duration(c.IntervalSec) * time.Second
		if interval < 5*time.Second {
			interval = 5 * time.Second
		}
		r.mu.Lock()
		r.nextDue[checkID] = time.Now().Add(interval)
		r.mu.Unlock()
	}
}

func (r *Runner) runOne(ctx context.Context, c models.Check) {
	out := probes.Run(ctx, c.Type, c.ConfigJSON, c.TimeoutMs, c.Retries)
	checkedAt := time.Now().UTC()
	res := store.Result{
		ID:        uuid.NewString(),
		CheckID:   c.ID,
		OK:        out.OK,
		LatencyMs: out.LatencyMs,
		Message:   out.Message,
		CheckedAt: checkedAt,
	}
	if err := r.Store.InsertResult(ctx, res); err != nil {
		log.Printf("agent runner: persist check %d: %v", c.ID, err)
		return
	}
	if r.AfterResult != nil {
		r.AfterResult()
	}
}
