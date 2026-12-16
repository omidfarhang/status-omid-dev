package scheduler

import (
	"context"
	"fmt"
	"slices"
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

	evaluation, err := e.rollupState(ctx, check)
	if err != nil {
		return err
	}
	evaluation.At = in.CheckedAt
	if evaluation.At.IsZero() {
		evaluation.At = time.Now().UTC()
	}
	if err := e.applyEvaluation(ctx, check, evaluation); err != nil {
		return err
	}
	if evaluation.Severity == models.IncidentMajor && check.State == models.StateDown {
		_ = e.Store.EnsureMonitoringUpdate(ctx, check.ID, evaluation.Summary)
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
	evaluation, err := e.rollupState(ctx, check)
	if err != nil {
		return err
	}
	evaluation.At = time.Now().UTC()
	return e.applyEvaluation(ctx, check, evaluation)
}

func (e *Engine) applyEvaluation(ctx context.Context, check *models.Check, evaluation store.CheckEvaluation) error {
	id, opened, err := e.Store.ApplyCheckEvaluation(ctx, check.ID, evaluation)
	if err != nil {
		return err
	}

	event := alerts.Event{
		Check: *check, IncidentID: id, Summary: evaluation.Summary, Message: evaluation.Summary,
		FailureScope: evaluation.FailureScope,
	}
	event.Check.State = evaluation.State
	if evaluation.Severity == models.IncidentMinor && opened {
		event.Trigger = models.TriggerMinor
		e.fireAlert(ctx, event)
	}
	switch {
	case evaluation.Severity == models.IncidentMajor && check.State != models.StateDown:
		event.Trigger = models.TriggerDown
	case check.State == models.StateDown && (evaluation.Recover || evaluation.Severity == models.IncidentMinor):
		event.Trigger = models.TriggerRecovery
		if evaluation.Severity == models.IncidentMinor {
			event.Summary = fmt.Sprintf("Check %q is reachable again from some locations", check.Name)
		} else {
			event.Summary = fmt.Sprintf("Check %q recovered", check.Name)
		}
	default:
		return nil
	}
	e.fireAlert(ctx, event)
	return nil
}

func (e *Engine) rollupState(ctx context.Context, check *models.Check) (store.CheckEvaluation, error) {
	now := time.Now().UTC()
	if check.MuteUntil != nil && check.MuteUntil.After(now) {
		return store.CheckEvaluation{State: models.StateMaintenance}, nil
	}
	inWindow, err := e.Store.IsCheckInMaintenanceWindow(ctx, check.ID, now)
	if err != nil {
		return store.CheckEvaluation{}, err
	}
	if inWindow {
		return store.CheckEvaluation{State: models.StateMaintenance}, nil
	}

	assignees, err := e.Store.AssignmentAgentStates(ctx, check.ID)
	if err != nil {
		return store.CheckEvaluation{}, err
	}

	onlineAssignees := 0
	failureScope := &models.CheckFailureScope{AssignedCount: len(assignees), Locations: []string{}}
	anySuccess := false
	anyWarn := false
	failedOffline := false
	failureMessage := ""

	for _, a := range assignees {
		if !a.Online {
			failedOffline = failedOffline || a.Fail >= check.FailThreshold
			continue
		}
		onlineAssignees++
		if a.Fail >= check.FailThreshold {
			failureScope.Locations = append(failureScope.Locations, a.Name)
			if failureMessage == "" {
				failureMessage = a.LastMessage
			}
		}
		if a.Succ > 0 {
			anySuccess = true
			if isSSLWarnMessage(a.LastMessage) {
				anyWarn = true
			}
		}
	}

	if onlineAssignees == 0 {
		return store.CheckEvaluation{State: models.StateUnknown}, nil
	}
	slices.Sort(failureScope.Locations)
	if len(failureScope.Locations) == onlineAssignees {
		if failureMessage == "" {
			failureMessage = fmt.Sprintf("Check %q is down", check.Name)
		}
		return store.CheckEvaluation{State: models.StateDown, Severity: models.IncidentMajor, Summary: failureMessage, FailureScope: failureScope}, nil
	}
	if len(failureScope.Locations) > 0 {
		evaluation := store.CheckEvaluation{State: models.StateWarn}
		if anySuccess {
			evaluation.Severity = models.IncidentMinor
			evaluation.FailureScope = failureScope
			evaluation.Summary = failureMessage
			if evaluation.Summary == "" {
				evaluation.Summary = fmt.Sprintf("Check %q failed in some locations", check.Name)
			}
		}
		return evaluation, nil
	}
	if anySuccess {
		state := models.StateUp
		if anyWarn {
			state = models.StateWarn
		}
		return store.CheckEvaluation{State: state, Recover: !failedOffline}, nil
	}
	switch check.State {
	case models.StateUp, models.StateWarn, models.StateDown:
		return store.CheckEvaluation{State: check.State}, nil
	default:
		return store.CheckEvaluation{State: models.StateUnknown}, nil
	}
}

func isSSLWarnMessage(msg string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(msg)), "ssl_warn")
}
