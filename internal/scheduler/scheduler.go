package scheduler

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

// Engine ingests results and updates check/incident state.
type Engine struct {
	Store *store.Store

	mu       sync.Mutex
	listeners []func()
}

// OnChange registers a callback when assignments/config may have changed.
func (e *Engine) OnChange(fn func()) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.listeners = append(e.listeners, fn)
}

// NotifyChange wakes local agent / future WS publishers.
func (e *Engine) NotifyChange() {
	e.mu.Lock()
	fns := append([]func(){}, e.listeners...)
	e.mu.Unlock()
	for _, fn := range fns {
		fn()
	}
}

// IngestOutcome records a probe outcome from an agent.
func (e *Engine) IngestOutcome(ctx context.Context, checkID, agentID int64, ok bool, latencyMs int, message string, checkedAt time.Time) error {
	if checkedAt.IsZero() {
		checkedAt = time.Now().UTC()
	}
	id := uuid.NewString()
	return e.IngestResult(ctx, store.InsertResultInput{
		ID:        id,
		CheckID:   checkID,
		AgentID:   agentID,
		OK:        ok,
		LatencyMs: latencyMs,
		Message:   message,
		CheckedAt: checkedAt,
	})
}

// IngestResult persists a result (idempotent) and runs the state machine.
func (e *Engine) IngestResult(ctx context.Context, in store.InsertResultInput) error {
	check, err := e.Store.GetCheck(ctx, in.CheckID)
	if err != nil {
		return err
	}

	inserted, err := e.Store.InsertResult(ctx, in)
	if err != nil {
		return err
	}
	if !inserted {
		return nil // duplicate replay
	}

	failures, successes, err := e.Store.UpsertRuntime(
		ctx, in.CheckID, in.AgentID, in.OK, in.LatencyMs, in.Message, in.CheckedAt, check.FailThreshold,
	)
	if err != nil {
		return err
	}

	state, err := e.rollupState(ctx, check)
	if err != nil {
		return err
	}
	if err := e.Store.SetCheckState(ctx, check.ID, state); err != nil {
		return err
	}

	// Incidents: open when this agent crossed fail threshold into DOWN rollup;
	// resolve when rollup recovers to UP.
	prevState := check.State
	if state == models.StateDown && prevState != models.StateDown {
		summary := in.Message
		if summary == "" {
			summary = fmt.Sprintf("Check %q is down", check.Name)
		}
		if _, err := e.Store.OpenIncident(ctx, check.ID, summary, in.CheckedAt); err != nil {
			return err
		}
	}
	if state == models.StateUp && prevState == models.StateDown {
		if _, err := e.Store.ResolveOpenIncident(ctx, check.ID, in.CheckedAt); err != nil {
			return err
		}
	}

	// Also open if we just hit threshold while already somehow down-ish without incident
	// (e.g. first failure path when prev was unknown).
	_ = failures
	_ = successes
	return nil
}

// ReevaluateCheck recomputes rolled-up state for a check without inserting a result.
// Used by the offline sweeper when assignees go stale.
func (e *Engine) ReevaluateCheck(ctx context.Context, checkID int64) error {
	check, err := e.Store.GetCheck(ctx, checkID)
	if err != nil {
		return err
	}
	state, err := e.rollupState(ctx, check)
	if err != nil {
		return err
	}
	if state == check.State {
		return nil
	}
	return e.Store.SetCheckState(ctx, check.ID, state)
}

func (e *Engine) rollupState(ctx context.Context, check *models.Check) (string, error) {
	if check.MuteUntil != nil && check.MuteUntil.After(time.Now().UTC()) {
		return models.StateMaintenance, nil
	}

	assignees, err := e.Store.AssignmentAgentStates(ctx, check.ID)
	if err != nil {
		return models.StateUnknown, err
	}
	if len(assignees) == 0 {
		return models.StateUnknown, nil
	}

	anyOnline := false
	anyDown := false
	anySuccess := false

	for _, a := range assignees {
		if !a.Online {
			continue
		}
		anyOnline = true
		if a.Fail >= check.FailThreshold {
			anyDown = true
		}
		if a.Succ > 0 {
			anySuccess = true
		}
	}

	if !anyOnline {
		return models.StateUnknown, nil
	}
	// DOWN if any online assignee met the fail threshold.
	if anyDown {
		return models.StateDown, nil
	}
	// Recovery / healthy: at least one online agent reported a fresh success streak.
	if anySuccess {
		return models.StateUp, nil
	}
	// Below-threshold failures: keep prior stable state so blips do not flip to unknown.
	switch check.State {
	case models.StateUp:
		return models.StateUp, nil
	case models.StateDown:
		// Stay down until a success clears the streak (anySuccess above).
		return models.StateDown, nil
	default:
		return models.StateUnknown, nil
	}
}
