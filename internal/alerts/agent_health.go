package alerts

import (
	"context"
	"fmt"
	"strings"
	"unicode"

	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

type AgentHealthDestination struct {
	ChannelID int64
	RuleID    *int64
}

func (d *Dispatcher) NotifyAgentHealth(ctx context.Context, event store.AgentHealthEvent, destinations []AgentHealthDestination) error {
	trigger := models.TriggerDown
	if event.Phase == "recovery" {
		trigger = models.TriggerRecovery
	}
	name := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, event.AgentName)
	subject := fmt.Sprintf("[%s] Agent %s — %s", strings.ToUpper(trigger), name, event.Summary)
	correlation := "status-agent-health-" + event.Episode
	message := Message{
		Subject: subject, Text: fmt.Sprintf("Agent: %s (id=%d)\n%s\n", name, event.AgentID, event.Summary),
		Trigger: trigger, Summary: event.Summary, CorrelationKey: correlation,
		Payload: map[string]any{
			"trigger": trigger, "kind": "agent_health", "agent_id": event.AgentID, "agent_name": name,
			"condition": event.Condition, "episode": event.Episode, "summary": event.Summary, "text": subject,
		},
	}
	for _, destination := range destinations {
		channelID := destination.ChannelID
		key := fmt.Sprintf("agent_health:%d:%s:%s:%d", event.AgentID, event.Episode, event.Phase, channelID)
		inserted, err := d.Store.TryInsertAgentHealthDelivery(ctx, key, channelID, destination.RuleID)
		if err != nil {
			return err
		}
		if inserted {
			d.deliver(ctx, channelID, key, message)
		}
	}
	return nil
}
