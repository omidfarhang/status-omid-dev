package scheduler

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/alerts"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

func StartAgentHealth(ctx context.Context, dispatcher *alerts.Dispatcher, channelIDs []int64) {
	ticker := time.NewTicker(OfflineSweepInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := sweepAgentHealth(ctx, dispatcher, channelIDs, time.Now()); err != nil && ctx.Err() == nil {
				log.Printf("agent health sweep: %v", err)
			}
		}
	}
}

func sweepAgentHealth(ctx context.Context, dispatcher *alerts.Dispatcher, channelIDs []int64, now time.Time) error {
	st := dispatcher.Store
	targets, err := st.AgentHealthTargets(ctx, now.Add(-models.AgentHealthFreshness))
	if err != nil {
		return err
	}
	rules, _, err := st.ListAlertRules(ctx, store.ListAlertRulesFilter{AgentHealthOnly: true})
	if err != nil {
		return err
	}
	destinations := make(map[int64][]alerts.AgentHealthDestination, len(targets))
	for _, target := range targets {
		var selected []alerts.AgentHealthDestination
		matched := false
		for _, rule := range rules {
			if rule.AgentID != nil && *rule.AgentID != target.ID {
				continue
			}
			matched = true
			if rule.Enabled {
				for _, channelID := range rule.ChannelIDs {
					selected = append(selected, alerts.AgentHealthDestination{ChannelID: channelID, RuleID: &rule.ID})
				}
			}
		}
		if !matched && target.Settings == nil {
			for _, channelID := range channelIDs {
				selected = append(selected, alerts.AgentHealthDestination{ChannelID: channelID})
			}
		}
		destinations[target.ID] = selected
		if len(selected) == 0 {
			continue
		}
		observe := func(condition string, failed bool, down, recovery string) error {
			summary := recovery
			if failed {
				summary = down
			}
			return st.ObserveAgentHealth(ctx, target.ID, condition, summary, failed)
		}
		if !target.Local {
			offline := target.LastSeen.Before(now.Add(-OfflineGrace))
			if err := observe("heartbeat", offline, "Stopped reporting", "Reporting resumed"); err != nil {
				return err
			}
			if offline {
				continue
			}
		}
		sample := target.Sample
		dnsThreshold, httpsThreshold := models.AgentHealthDefaultFailThreshold, models.AgentHealthDefaultFailThreshold
		if target.Settings != nil {
			if target.Settings.DNSFailThreshold > 0 {
				dnsThreshold = target.Settings.DNSFailThreshold
			}
			if target.Settings.HTTPSFailThreshold > 0 {
				httpsThreshold = target.Settings.HTTPSFailThreshold
			}
		}
		diagnostic := ""
		if sample.Gateway != nil {
			diagnostic = " (gateway ping failed or unavailable)"
			if *sample.Gateway {
				diagnostic = " (gateway ping succeeded)"
			}
		}
		if sample.GatewayIPv6 != nil {
			if *sample.GatewayIPv6 {
				diagnostic += " (IPv6 gateway ping succeeded)"
			} else {
				diagnostic += " (IPv6 gateway ping failed or unavailable)"
			}
		}
		if sample.DNS != nil && (*sample.DNS || target.DNSFailures >= dnsThreshold) {
			if err := observe("dns", !*sample.DNS, "DNS lookup failed"+diagnostic, "DNS lookup recovered"); err != nil {
				return err
			}
		}
		if sample.HTTPS != nil && (*sample.HTTPS || target.HTTPSFailures >= httpsThreshold) {
			if err := observe("https", !*sample.HTTPS, "Outbound HTTPS failed"+diagnostic, "Outbound HTTPS recovered"); err != nil {
				return err
			}
		}
		if sample.Scope != "host" && sample.Scope != "container" {
			continue
		}
		for _, disk := range sample.Disks {
			path := fmt.Sprintf("%s filesystem %s", sample.Scope, disk.Path)
			if err := observe("disk:"+sample.Scope+":"+disk.Path, disk.Low, "Low disk space on "+path, "Disk space recovered on "+path); err != nil {
				return err
			}
		}
		if sample.Memory != nil {
			if err := observe("memory:"+sample.Scope, *sample.Memory, "Sustained "+sample.Scope+" memory pressure", sample.Scope+" memory pressure cleared"); err != nil {
				return err
			}
		}
		if sample.CPU != nil {
			if err := observe("cpu:"+sample.Scope, *sample.CPU, "Sustained "+sample.Scope+" CPU saturation", sample.Scope+" CPU saturation cleared"); err != nil {
				return err
			}
		}
	}
	events, err := st.PendingAgentHealthEvents(ctx)
	if err != nil {
		return err
	}
	for _, event := range events {
		selected := destinations[event.AgentID]
		if len(selected) == 0 {
			continue
		}
		if err := dispatcher.NotifyAgentHealth(ctx, event, selected); err != nil {
			return err
		}
		if err := st.FinishAgentHealthEvent(ctx, event); err != nil {
			return err
		}
	}
	return nil
}
