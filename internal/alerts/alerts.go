package alerts

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/logutil"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

// Dispatcher evaluates alert rules and delivers notifications.
type Dispatcher struct {
	Store *store.Store
	// Now is optional; defaults to time.Now UTC.
	Now func() time.Time
}

func (d *Dispatcher) now() time.Time {
	if d.Now != nil {
		return d.Now().UTC()
	}
	return time.Now().UTC()
}

// Event is a trigger to evaluate against rules.
type Event struct {
	Trigger      string
	Check        models.Check
	IncidentID   int64
	Summary      string
	Message      string
	FailureScope *models.CheckFailureScope
}

// Notify evaluates enabled rules for the event and attempts delivery.
// Skips entirely when the check is muted or covered by an active maintenance window.
func (d *Dispatcher) Notify(ctx context.Context, ev Event) {
	if d == nil || d.Store == nil {
		return
	}
	muted, err := d.Store.IsCheckMuted(ctx, ev.Check.ID, d.now())
	if err != nil {
		log.Printf("alerts: mute/maintenance check: %v", err)
		return
	}
	if muted {
		return
	}

	rules, err := d.Store.ListEnabledAlertRules(ctx)
	if err != nil {
		log.Printf("alerts: list rules: %v", err)
		return
	}
	for _, rule := range rules {
		if !ruleHasTrigger(rule, ev.Trigger) {
			continue
		}
		for _, channelID := range rule.ChannelIDs {
			d.dispatchOne(ctx, rule, channelID, ev)
		}
	}
}

func ruleHasTrigger(rule models.AlertRule, trigger string) bool {
	for _, t := range rule.Triggers {
		if t == trigger {
			return true
		}
	}
	return false
}

func (d *Dispatcher) dispatchOne(ctx context.Context, rule models.AlertRule, channelID int64, ev Event) {
	dedupeKey := buildDedupeKey(rule, channelID, ev)
	cooldown := time.Duration(rule.CooldownSec) * time.Second
	if cooldown <= 0 {
		cooldown = 5 * time.Minute
	}

	// SSL warn/crit (and any repeating trigger without a stable incident id) use cooldown window.
	if ev.Trigger == models.TriggerSSLWarn || ev.Trigger == models.TriggerSSLCrit || ev.IncidentID == 0 {
		prefix := fmt.Sprintf("%s:%d:%d:%d:", ev.Trigger, ev.Check.ID, rule.ID, channelID)
		exists, err := d.Store.RecentAlertEventExists(ctx, prefix, d.now().Add(-cooldown))
		if err != nil {
			log.Printf("alerts: cooldown lookup: %v", err)
			return
		}
		if exists {
			return
		}
		// Unique per cooldown bucket so UNIQUE(dedupe_key) still holds across windows.
		bucket := d.now().Unix() / int64(cooldown.Seconds())
		dedupeKey = fmt.Sprintf("%s:%d:%d:%d:%d", ev.Trigger, ev.Check.ID, rule.ID, channelID, bucket)
	}

	inserted, err := d.Store.TryInsertAlertEvent(ctx, dedupeKey, rule.ID, channelID, "pending", "")
	if err != nil {
		log.Printf("alerts: insert event: %v", err)
		return
	}
	if !inserted {
		return // deduped
	}

	d.deliver(ctx, channelID, dedupeKey, formatMessage(ev))
}

func (d *Dispatcher) deliver(ctx context.Context, channelID int64, dedupeKey string, body Message) {
	ch, err := d.Store.GetAlertChannel(ctx, channelID)
	if err != nil {
		_ = d.Store.UpdateAlertEventStatus(ctx, dedupeKey, "error", "channel not found")
		return
	}

	sendErr := Send(ctx, ch.Type, ch.ConfigJSON, body)
	if sendErr != nil {
		log.Printf("alerts: send %s channel %d: %s", ch.Type, ch.ID, logutil.Scrub(sendErr.Error()))
		_ = d.Store.UpdateAlertEventStatus(ctx, dedupeKey, "error", logutil.Scrub(sendErr.Error()))
		return
	}
	_ = d.Store.UpdateAlertEventStatus(ctx, dedupeKey, "sent", "")
}

func buildDedupeKey(rule models.AlertRule, channelID int64, ev Event) string {
	if ev.IncidentID > 0 {
		return fmt.Sprintf("%s:%d:%d:%d:%d", ev.Trigger, ev.Check.ID, ev.IncidentID, rule.ID, channelID)
	}
	return fmt.Sprintf("%s:%d:%d:%d", ev.Trigger, ev.Check.ID, rule.ID, channelID)
}

// Message is the notification content shared by all channel types.
type Message struct {
	Subject        string
	Text           string
	Trigger        string
	CheckID        int64
	CheckName      string
	Summary        string
	IncidentID     int64
	Payload        map[string]any
	CorrelationKey string
}

func formatMessage(ev Event) Message {
	checkName := ev.Check.Name
	summary := ev.Summary
	if summary == "" {
		summary = ev.Message
	}
	subject := fmt.Sprintf("[%s] %s — %s", strings.ToUpper(ev.Trigger), checkName, summary)
	text := fmt.Sprintf("Trigger: %s\nCheck: %s (id=%d)\n", ev.Trigger, checkName, ev.Check.ID)
	payload := map[string]any{
		"trigger":     ev.Trigger,
		"check_id":    ev.Check.ID,
		"check_name":  checkName,
		"summary":     summary,
		"message":     ev.Message,
		"incident_id": ev.IncidentID,
	}
	if scope := ev.FailureScope; scope != nil && len(scope.Locations) > 0 {
		names := strings.Join(scope.Locations, ", ")
		impact := "Down in " + names
		if ev.Trigger == models.TriggerRecovery {
			impact = "Still down in " + names
		} else if scope.AllLocationsDown() && scope.AssignedCount > 1 {
			impact = "Down at all monitored locations"
		}
		subject = fmt.Sprintf("[%s] %s — %s", strings.ToUpper(ev.Trigger), checkName, impact)
		text += fmt.Sprintf("Failing locations (%d of %d assigned): %s\n", len(scope.Locations), scope.AssignedCount, names)
		payload["failure_scope"] = scope
	}
	text += summary + "\n"
	if ev.IncidentID > 0 {
		text += fmt.Sprintf("Incident: %d\n", ev.IncidentID)
	}
	payload["text"] = subject
	return Message{
		Subject:    subject,
		Text:       text,
		Trigger:    ev.Trigger,
		CheckID:    ev.Check.ID,
		CheckName:  checkName,
		Summary:    summary,
		IncidentID: ev.IncidentID,
		Payload:    payload,
	}
}
