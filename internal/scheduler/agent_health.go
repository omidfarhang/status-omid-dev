package scheduler

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/alerts"
	"github.com/omidfarhang/status-omid-dev/internal/models"
)

func StartAgentHealth(ctx context.Context, dispatcher *alerts.Dispatcher, channelIDs []int64) {
	if len(channelIDs) == 0 {
		return
	}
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
	for _, target := range targets {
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
		diagnostic := ""
		if sample.Gateway != nil {
			diagnostic = " (gateway ping failed or unavailable)"
			if *sample.Gateway {
				diagnostic = " (gateway ping succeeded)"
			}
		}
		if sample.DNS != nil {
			if err := observe("dns", !*sample.DNS, "Default resolver lookup failed"+diagnostic, "Default resolver lookup recovered"); err != nil {
				return err
			}
		}
		if sample.HTTPS != nil {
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
		if err := dispatcher.NotifyAgentHealth(ctx, event, channelIDs); err != nil {
			return err
		}
		if err := st.FinishAgentHealthEvent(ctx, event); err != nil {
			return err
		}
	}
	return nil
}
