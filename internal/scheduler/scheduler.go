package scheduler

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/omidfarhang/status-omid-dev/internal/alerts"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

// ConfigBroadcaster publishes config-change signals to other main replicas (HA).
type ConfigBroadcaster interface {
	PublishConfigChange(ctx context.Context)
}

// Engine ingests results and updates check/incident state.
type Engine struct {
	Store  *store.Store
	Alerts *alerts.Dispatcher
	// Broadcaster is optional; when set, NotifyChange also fans out to other replicas.
	Broadcaster ConfigBroadcaster

	mu        sync.Mutex
	listeners []func()
}

// OnChange registers a callback when assignments/config may have changed.
func (e *Engine) OnChange(fn func()) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.listeners = append(e.listeners, fn)
}

// NotifyChange wakes local agent / WS hubs and optionally other HA replicas.
func (e *Engine) NotifyChange() {
	e.notifyLocal()
	e.mu.Lock()
	bus := e.Broadcaster
	e.mu.Unlock()
	if bus != nil {
		bus.PublishConfigChange(context.Background())
	}
}

// NotifyChangeFromPeer wakes local listeners after another replica published a
// config change. Does not re-broadcast (avoids NOTIFY loops).
func (e *Engine) NotifyChangeFromPeer() {
	e.notifyLocal()
}

func (e *Engine) notifyLocal() {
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
// Batch multi-row ingest on main is deferred until check/agent volume warrants it.
// Rejects results from agents that are not assigned to the check.
func (e *Engine) IngestResult(ctx context.Context, in store.InsertResultInput) error {
	check, err := e.Store.GetCheck(ctx, in.CheckID)
	if err != nil {
		return err
	}

	assigned, err := e.Store.IsCheckAssignedToAgent(ctx, in.CheckID, in.AgentID)
	if err != nil {
		return err
	}
	if !assigned {
		return store.ErrNotAssigned
	}

	inserted, err := e.Store.InsertResult(ctx, in)
	if err != nil {
		return err
	}
	if !inserted {
		return nil // duplicate replay
	}

	_, _, err = e.Store.UpsertRuntime(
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

	prevState := check.State
	if state == models.StateDown && prevState != models.StateDown {
		summary := in.Message
		if summary == "" {
			summary = fmt.Sprintf("Check %q is down", check.Name)
		}
		inc, err := e.Store.OpenIncident(ctx, check.ID, summary, in.CheckedAt)
		if err != nil {
			return err
		}
		if inc != nil {
			e.fireAlert(ctx, alerts.Event{
				Trigger:    models.TriggerDown,
				Check:      *check,
				IncidentID: inc.ID,
				Summary:    summary,
				Message:    in.Message,
			})
		}
	}
	// Sustained DOWN: promote timeline from investigating → monitoring (once).
	if state == models.StateDown && prevState == models.StateDown {
		msg := in.Message
		if msg == "" {
			msg = "Still failing; monitoring"
		}
		_ = e.Store.EnsureMonitoringUpdate(ctx, check.ID, msg)
	}
	// Leaving DOWN for up or warn closes the incident (SSL warn is still a recovery from outage).
	if prevState == models.StateDown && (state == models.StateUp || state == models.StateWarn) {
		inc, err := e.Store.ResolveOpenIncident(ctx, check.ID, in.CheckedAt)
		if err != nil {
			return err
		}
		incidentID := int64(0)
		if inc != nil {
			incidentID = inc.ID
		}
		e.fireAlert(ctx, alerts.Event{
			Trigger:    models.TriggerRecovery,
			Check:      *check,
			IncidentID: incidentID,
			Summary:    fmt.Sprintf("Check %q recovered", check.Name),
			Message:    in.Message,
		})
	}

	// SSL warn/crit alerts based on result message prefix (warn stays OK=true).
	if check.Type == models.CheckTypeSSL {
		msg := strings.ToLower(in.Message)
		switch {
		case strings.HasPrefix(msg, "ssl_crit"):
			e.fireAlert(ctx, alerts.Event{
				Trigger: models.TriggerSSLCrit,
				Check:   *check,
				Summary: in.Message,
				Message: in.Message,
			})
		case strings.HasPrefix(msg, "ssl_warn"):
			e.fireAlert(ctx, alerts.Event{
				Trigger: models.TriggerSSLWarn,
				Check:   *check,
				Summary: in.Message,
				Message: in.Message,
			})
		}
	}

	return nil
}

func (e *Engine) fireAlert(ctx context.Context, ev alerts.Event) {
	if e.Alerts == nil {
		return
	}
	e.Alerts.Notify(ctx, ev)
}

// ReevaluateCheck recomputes rolled-up state for a check without inserting a result.
// Used by the offline sweeper when assignees go stale or mute expires.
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
	now := time.Now().UTC()
	if check.MuteUntil != nil && check.MuteUntil.After(now) {
		return models.StateMaintenance, nil
	}
	inWindow, err := e.Store.IsCheckInMaintenanceWindow(ctx, check.ID, now)
	if err != nil {
		return models.StateUnknown, err
	}
	if inWindow {
		return models.StateMaintenance, nil
	}

	assignees, err := e.Store.AssignmentAgentStates(ctx, check.ID)
	if err != nil {
		return models.StateUnknown, err
	}
	if len(assignees) == 0 {
		return models.StateUnknown, nil
	}

	onlineAssignees := 0
	downAssignees := 0
	anySuccess := false
	anyWarn := false

	for _, a := range assignees {
		if !a.Online {
			continue
		}
		onlineAssignees++
		if a.Fail >= check.FailThreshold {
			downAssignees++
		}
		if a.Succ > 0 {
			anySuccess = true
			if isSSLWarnMessage(a.LastMessage) {
				anyWarn = true
			}
		}
	}

	if onlineAssignees == 0 {
		return models.StateUnknown, nil
	}
	// DOWN only when every online location has met the fail threshold.
	if downAssignees == onlineAssignees {
		return models.StateDown, nil
	}
	// Partial location failure → degraded/warn (yellow), not a full outage.
	if downAssignees > 0 {
		return models.StateWarn, nil
	}
	// SSL warn (and similar): success streak with warn message → visible warn, not plain UP.
	if anyWarn {
		return models.StateWarn, nil
	}
	// Recovery / healthy: at least one online agent reported a fresh success streak.
	if anySuccess {
		return models.StateUp, nil
	}
	// Below-threshold failures: keep prior stable state so blips do not flip to unknown.
	switch check.State {
	case models.StateUp, models.StateWarn:
		return check.State, nil
	case models.StateDown:
		// Stay down until a success clears the streak (anySuccess above).
		return models.StateDown, nil
	default:
		return models.StateUnknown, nil
	}
}

func isSSLWarnMessage(msg string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(msg)), "ssl_warn")
}
