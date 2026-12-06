// Package seed inserts optional local demo data (checks, results, incidents, status page).
package seed

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

const (
	settingsKey     = "demo_seeded"
	settingsVersion = "6"
	demoNamePrefix  = "Demo — "
)

// SettingsVersion is the current demo_seeded settings value.
func SettingsVersion() string { return settingsVersion }

// Result summarizes what SeedDemo did.
type Result struct {
	Skipped      bool
	Repaired     bool // upgraded an older seed (e.g. published status page)
	Checks       int
	Results      int
	Incidents    int
	OpenIncident int
	StatusPage   bool
	Maintenance  int
	Channels     int
	Rules        int
	AlertEvents  int
}

type demoCheck struct {
	Name          string
	Type          string
	Config        json.RawMessage
	IntervalSec   int
	TimeoutMs     int
	FailThreshold int
	FinalState    string
	LeaveDown     bool
	LeaveWarn     bool // SSL-style warn: ok results with ssl_warn message
}

// SeedDemo inserts demo checks, synthetic history, sample incidents, maintenance
// windows, alert channels/rules/events, and publishes three public status pages.
// Idempotent via settings.demo_seeded=6. Caller must ensure the built-in Local agent exists.
func SeedDemo(ctx context.Context, st *store.Store) (Result, error) {
	var out Result

	var existing string
	err := st.DB.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, settingsKey).Scan(&existing)
	if err != nil && err != sql.ErrNoRows {
		return out, fmt.Errorf("check demo_seeded: %w", err)
	}
	if err == nil && existing == settingsVersion {
		out.Skipped = true
		return out, nil
	}
	if err == nil && existing != "" {
		// Older seed present: publish status page / add maintenance / alerts / bump version without duplicating checks.
		if err := repairStatusPage(ctx, st, &out); err != nil {
			return out, err
		}
		if err := seedDemoMaintenanceIfNeeded(ctx, st, &out); err != nil {
			return out, err
		}
		if err := seedDemoAlertsIfNeeded(ctx, st, &out); err != nil {
			return out, err
		}
		if err := markSeeded(ctx, st); err != nil {
			return out, err
		}
		out.Repaired = true
		return out, nil
	}

	agentID, err := st.LocalAgentID(ctx)
	if err != nil {
		return out, fmt.Errorf("local agent: %w", err)
	}

	demos := []demoCheck{
		{
			Name:          demoNamePrefix + "example.com HTTP",
			Type:          models.CheckTypeHTTP,
			Config:        json.RawMessage(`{"url":"https://example.com","expected_status":200}`),
			IntervalSec:   60,
			TimeoutMs:     5000,
			FailThreshold: 2,
			FinalState:    models.StateUp,
		},
		{
			Name:          demoNamePrefix + "Cloudflare DNS TCP",
			Type:          models.CheckTypeTCP,
			Config:        json.RawMessage(`{"host":"1.1.1.1","port":53}`),
			IntervalSec:   60,
			TimeoutMs:     3000,
			FailThreshold: 2,
			FinalState:    models.StateUp,
		},
		{
			Name:          demoNamePrefix + "example.com DNS",
			Type:          models.CheckTypeDNS,
			Config:        json.RawMessage(`{"name":"example.com","record_type":"A"}`),
			IntervalSec:   120,
			TimeoutMs:     3000,
			FailThreshold: 2,
			FinalState:    models.StateUp,
		},
		{
			Name:          demoNamePrefix + "example.com SSL",
			Type:          models.CheckTypeSSL,
			Config:        json.RawMessage(`{"host":"example.com","port":443,"warn_days":30,"crit_days":7}`),
			IntervalSec:   3600,
			TimeoutMs:     5000,
			FailThreshold: 1,
			FinalState:    models.StateWarn,
			LeaveWarn:     true,
		},
		{
			Name:          demoNamePrefix + "unreachable HTTP",
			Type:          models.CheckTypeHTTP,
			Config:        json.RawMessage(`{"url":"http://127.0.0.1:9","expected_status":200}`),
			IntervalSec:   60,
			TimeoutMs:     1000,
			FailThreshold: 1,
			FinalState:    models.StateDown,
			LeaveDown:     true,
		},
	}

	now := time.Now().UTC()
	checkIDs := make([]int64, 0, len(demos))
	var firstHealthyID int64

	for _, d := range demos {
		c, err := st.CreateCheck(ctx, store.CreateCheckInput{
			Name:          d.Name,
			Type:          d.Type,
			Config:        d.Config,
			IntervalSec:   d.IntervalSec,
			TimeoutMs:     d.TimeoutMs,
			Retries:       0,
			FailThreshold: d.FailThreshold,
			AgentIDs:      []int64{agentID},
		})
		if err != nil {
			return out, fmt.Errorf("create check %q: %w", d.Name, err)
		}
		out.Checks++
		checkIDs = append(checkIDs, c.ID)
		if firstHealthyID == 0 && !d.LeaveDown {
			firstHealthyID = c.ID
		}

		n, err := seedHistory(ctx, st, c.ID, agentID, d, now)
		if err != nil {
			return out, fmt.Errorf("history for %q: %w", d.Name, err)
		}
		out.Results += n

		if err := st.SetCheckState(ctx, c.ID, d.FinalState); err != nil {
			return out, fmt.Errorf("state for %q: %w", d.Name, err)
		}

		if d.LeaveDown {
			opened := now.Add(-45 * time.Minute)
			inc, err := st.OpenIncident(ctx, c.ID, "Connection refused (demo open incident)", opened)
			if err != nil {
				return out, fmt.Errorf("open incident for %q: %w", d.Name, err)
			}
			if _, err := st.CreateIncidentUpdate(ctx, inc.ID, models.IncidentUpdateInvestigating, "Demo: probe target is intentionally unreachable."); err != nil {
				return out, fmt.Errorf("incident update for %q: %w", d.Name, err)
			}
			out.Incidents++
			out.OpenIncident++
			continue
		}

		// Historical resolved incident ~18h ago for the first up check only.
		if out.Incidents == 0 {
			opened := now.Add(-18 * time.Hour)
			resolved := opened.Add(25 * time.Minute)
			inc, err := st.OpenIncident(ctx, c.ID, "Elevated latency / brief outage (demo)", opened)
			if err != nil {
				return out, fmt.Errorf("historical incident for %q: %w", d.Name, err)
			}
			if _, err := st.CreateIncidentUpdate(ctx, inc.ID, models.IncidentUpdateMonitoring, "Demo: monitoring after brief failures."); err != nil {
				return out, fmt.Errorf("historical incident update: %w", err)
			}
			if _, err := st.ResolveOpenIncident(ctx, c.ID, resolved); err != nil {
				return out, fmt.Errorf("resolve historical incident: %w", err)
			}
			out.Incidents++
		}
	}

	if err := publishStatusPages(ctx, st, checkIDs); err != nil {
		return out, err
	}
	out.StatusPage = true

	n, err := createDemoMaintenanceWindows(ctx, st, checkIDs, firstHealthyID, now)
	if err != nil {
		return out, err
	}
	out.Maintenance = n

	if err := createDemoAlerts(ctx, st, checkIDs, firstHealthyID, now, &out); err != nil {
		return out, err
	}

	if err := markSeeded(ctx, st); err != nil {
		return out, err
	}
	return out, nil
}

// createDemoAlerts inserts sample SMTP/webhook channels, rules, and delivery history.
func createDemoAlerts(ctx context.Context, st *store.Store, checkIDs []int64, firstHealthyID int64, now time.Time, out *Result) error {
	webhook, err := st.CreateAlertChannel(ctx, store.CreateAlertChannelInput{
		Type: models.AlertChannelWebhook,
		Name: demoNamePrefix + "ops webhook",
		Config: json.RawMessage(`{
			"url":"https://example.com/hooks/demo-status",
			"headers":{"X-Demo":"status-seed"}
		}`),
	})
	if err != nil {
		return fmt.Errorf("demo webhook channel: %w", err)
	}
	out.Channels++

	smtp, err := st.CreateAlertChannel(ctx, store.CreateAlertChannelInput{
		Type: models.AlertChannelSMTP,
		Name: demoNamePrefix + "ops email",
		Config: json.RawMessage(`{
			"host":"smtp.example.com",
			"port":587,
			"username":"status-demo",
			"password":"",
			"from":"alerts@example.com",
			"to":["ops@example.com"],
			"tls":true
		}`),
	})
	if err != nil {
		return fmt.Errorf("demo smtp channel: %w", err)
	}
	out.Channels++

	downRule, err := st.CreateAlertRule(ctx, store.CreateAlertRuleInput{
		Name:        demoNamePrefix + "down & recovery",
		Triggers:    []string{models.TriggerDown, models.TriggerRecovery},
		ChannelIDs:  []int64{webhook.ID, smtp.ID},
		CooldownSec: 300,
		Enabled:     true,
	})
	if err != nil {
		return fmt.Errorf("demo down rule: %w", err)
	}
	out.Rules++

	sslRule, err := st.CreateAlertRule(ctx, store.CreateAlertRuleInput{
		Name:        demoNamePrefix + "SSL warnings",
		Triggers:    []string{models.TriggerSSLWarn, models.TriggerSSLCrit},
		ChannelIDs:  []int64{webhook.ID},
		CooldownSec: 3600,
		Enabled:     true,
	})
	if err != nil {
		return fmt.Errorf("demo ssl rule: %w", err)
	}
	out.Rules++

	checkID := firstHealthyID
	if checkID == 0 && len(checkIDs) > 0 {
		checkID = checkIDs[0]
	}
	if checkID == 0 {
		checkID = 1
	}

	type sampleEvent struct {
		key       string
		ruleID    *int64
		channelID int64
		status    string
		detail    string
		at        time.Time
	}
	downRuleID := downRule.ID
	sslRuleID := sslRule.ID
	samples := []sampleEvent{
		{
			key:       fmt.Sprintf("down:%d:9001:%d:%d", checkID, downRuleID, webhook.ID),
			ruleID:    &downRuleID,
			channelID: webhook.ID,
			status:    "sent",
			at:        now.Add(-3 * time.Hour),
		},
		{
			key:       fmt.Sprintf("down:%d:9001:%d:%d", checkID, downRuleID, smtp.ID),
			ruleID:    &downRuleID,
			channelID: smtp.ID,
			status:    "error",
			detail:    "dial tcp: lookup smtp.example.com: no such host (demo)",
			at:        now.Add(-3 * time.Hour).Add(2 * time.Second),
		},
		{
			key:       fmt.Sprintf("recovery:%d:9001:%d:%d", checkID, downRuleID, webhook.ID),
			ruleID:    &downRuleID,
			channelID: webhook.ID,
			status:    "sent",
			at:        now.Add(-2 * time.Hour),
		},
		{
			key:       fmt.Sprintf("ssl_warn:%d:%d:%d:%d", checkID, sslRuleID, webhook.ID, now.Unix()/3600),
			ruleID:    &sslRuleID,
			channelID: webhook.ID,
			status:    "sent",
			at:        now.Add(-26 * time.Hour),
		},
		{
			key:       fmt.Sprintf("test:%d:%d", webhook.ID, now.UnixNano()),
			channelID: webhook.ID,
			status:    "sent",
			at:        now.Add(-15 * time.Minute),
		},
	}
	for _, s := range samples {
		chID := s.channelID
		if err := st.InsertAlertEvent(ctx, s.key, s.ruleID, &chID, s.status, s.detail); err != nil {
			return fmt.Errorf("demo alert event: %w", err)
		}
		if _, err := st.DB.ExecContext(ctx, `
			UPDATE alert_events SET created_at = ? WHERE dedupe_key = ?
		`, s.at.UTC().Format(time.RFC3339Nano), s.key); err != nil {
			return fmt.Errorf("demo alert event timestamp: %w", err)
		}
		out.AlertEvents++
	}
	return nil
}

// seedDemoAlertsIfNeeded adds sample alert config when an older seed had none.
func seedDemoAlertsIfNeeded(ctx context.Context, st *store.Store, out *Result) error {
	channels, _, err := st.ListAlertChannels(ctx, store.ListAlertChannelsFilter{})
	if err != nil {
		return fmt.Errorf("list alert channels: %w", err)
	}
	for _, ch := range channels {
		if strings.HasPrefix(ch.Name, demoNamePrefix) {
			return nil
		}
	}

	checks, _, err := st.ListChecks(ctx, store.ListChecksFilter{})
	if err != nil {
		return fmt.Errorf("list checks for alert seed: %w", err)
	}
	ids := make([]int64, 0, len(checks))
	var firstHealthyID int64
	for _, c := range checks {
		if !strings.HasPrefix(c.Name, demoNamePrefix) {
			continue
		}
		ids = append(ids, c.ID)
		if firstHealthyID == 0 && c.State != models.StateDown {
			firstHealthyID = c.ID
		}
	}
	if firstHealthyID == 0 && len(ids) > 0 {
		firstHealthyID = ids[0]
	}

	return createDemoAlerts(ctx, st, ids, firstHealthyID, time.Now().UTC(), out)
}

// createDemoMaintenanceWindows inserts a few sample windows for the admin UI and
// public status page (active, upcoming one-shot, and weekly recurring).
func createDemoMaintenanceWindows(ctx context.Context, st *store.Store, checkIDs []int64, firstHealthyID int64, now time.Time) (int, error) {
	now = now.UTC()
	scoped := []int64{}
	if firstHealthyID > 0 {
		scoped = []int64{firstHealthyID}
	}
	var secondID int64
	for _, id := range checkIDs {
		if id != firstHealthyID {
			secondID = id
			break
		}
	}

	type sample struct {
		title       string
		description string
		starts      time.Time
		ends        time.Time
		recurrence  string
		until       *time.Time
		checkIDs    []int64
	}

	upcomingStart := now.Add(24 * time.Hour).Truncate(time.Hour)
	activeStart := now.Add(-30 * time.Minute)
	weeklyStart := now.Truncate(time.Hour).Add(2 * time.Hour)
	if !weeklyStart.After(now) {
		weeklyStart = weeklyStart.Add(24 * time.Hour)
	}
	weeklyUntil := now.Add(60 * 24 * time.Hour)

	samples := []sample{
		{
			title:       demoNamePrefix + "database failover",
			description: "Planned primary DB failover; brief connection blips expected.",
			starts:      upcomingStart,
			ends:        upcomingStart.Add(2 * time.Hour),
			checkIDs:    scoped,
		},
		{
			title:       demoNamePrefix + "edge CDN purge",
			description: "Active maintenance window so the admin and public pages show an in-progress event.",
			starts:      activeStart,
			ends:        now.Add(90 * time.Minute),
			checkIDs:    nil, // all checks
		},
		{
			title:       demoNamePrefix + "weekly patch window",
			description: "Recurring weekly maintenance for security patches.",
			starts:      weeklyStart,
			ends:        weeklyStart.Add(1 * time.Hour),
			recurrence:  models.RecurrenceWeekly,
			until:       &weeklyUntil,
			checkIDs:    nil,
		},
	}
	if secondID > 0 {
		samples = append(samples, sample{
			title:       demoNamePrefix + "TLS cert rotation",
			description: "Upcoming cert swap on a single check.",
			starts:      now.Add(72 * time.Hour).Truncate(time.Hour),
			ends:        now.Add(72 * time.Hour).Truncate(time.Hour).Add(45 * time.Minute),
			checkIDs:    []int64{secondID},
		})
	}

	n := 0
	for _, s := range samples {
		if _, err := st.CreateMaintenanceWindow(ctx, store.CreateMaintenanceWindowInput{
			Title:           s.title,
			Description:     s.description,
			StartsAt:        s.starts,
			EndsAt:          s.ends,
			Timezone:        "UTC",
			Recurrence:      s.recurrence,
			RecurrenceUntil: s.until,
			Enabled:         true,
			CheckIDs:        s.checkIDs,
		}); err != nil {
			return n, fmt.Errorf("demo maintenance %q: %w", s.title, err)
		}
		n++
	}
	return n, nil
}

// seedDemoMaintenanceIfNeeded adds sample windows when an older seed had none.
func seedDemoMaintenanceIfNeeded(ctx context.Context, st *store.Store, out *Result) error {
	existing, _, err := st.ListMaintenanceWindows(ctx, store.ListMaintenanceWindowsFilter{})
	if err != nil {
		return fmt.Errorf("list maintenance: %w", err)
	}
	for _, w := range existing {
		if strings.HasPrefix(w.Title, demoNamePrefix) {
			return nil
		}
	}

	checks, _, err := st.ListChecks(ctx, store.ListChecksFilter{})
	if err != nil {
		return fmt.Errorf("list checks for maintenance seed: %w", err)
	}
	ids := make([]int64, 0, len(checks))
	var firstHealthyID int64
	for _, c := range checks {
		if !strings.HasPrefix(c.Name, demoNamePrefix) {
			continue
		}
		ids = append(ids, c.ID)
		if firstHealthyID == 0 && c.State != models.StateDown {
			firstHealthyID = c.ID
		}
	}
	if len(ids) == 0 {
		return nil
	}
	if firstHealthyID == 0 {
		firstHealthyID = ids[0]
	}

	n, err := createDemoMaintenanceWindows(ctx, st, ids, firstHealthyID, time.Now().UTC())
	if err != nil {
		return err
	}
	out.Maintenance = n
	return nil
}

func publishStatusPages(ctx context.Context, st *store.Store, checkIDs []int64) error {
	websiteIDs, networkIDs := splitDemoCheckIDs(checkIDs)

	def, err := st.GetDefaultStatusPage(ctx)
	if err != nil {
		return fmt.Errorf("get default status page: %w", err)
	}
	if _, err := st.UpdateStatusPage(ctx, def.ID, store.StatusPageWriteInput{
		Slug:      "default",
		Title:     "Demo Status",
		Blurb:     "Local demo public status page — all sample components, history, and incidents.",
		IsDefault: true,
		CheckIDs:  checkIDs,
		Settings:  models.DefaultStatusPageSettings(),
	}); err != nil {
		return fmt.Errorf("default status page: %w", err)
	}

	pages := []store.StatusPageWriteInput{
		{
			Slug:     "website",
			Title:    "Demo Website",
			Blurb:    "HTTP and TLS checks for the public website.",
			CheckIDs: websiteIDs,
			Settings: models.DefaultStatusPageSettings(),
		},
		{
			Slug:     "network",
			Title:    "Demo Network",
			Blurb:    "DNS and TCP connectivity from the demo vantage.",
			CheckIDs: networkIDs,
			Settings: models.DefaultStatusPageSettings(),
		},
	}
	for _, in := range pages {
		existing, err := st.GetStatusPageBySlug(ctx, in.Slug)
		if err == nil {
			in.IsDefault = existing.IsDefault
			in.CustomHost = existing.CustomHost
			in.LogoURL = existing.LogoURL
			in.FaviconURL = existing.FaviconURL
			if _, err := st.UpdateStatusPage(ctx, existing.ID, in); err != nil {
				return fmt.Errorf("status page %q: %w", in.Slug, err)
			}
			continue
		}
		if !errors.Is(err, store.ErrNotFound) {
			return fmt.Errorf("lookup status page %q: %w", in.Slug, err)
		}
		if _, err := st.CreateStatusPage(ctx, in); err != nil {
			return fmt.Errorf("create status page %q: %w", in.Slug, err)
		}
	}
	return nil
}

// splitDemoCheckIDs partitions seeded checks by creation order into website vs network pages.
// Order matches SeedDemo demos: HTTP, TCP, DNS, SSL, unreachable HTTP.
func splitDemoCheckIDs(checkIDs []int64) (website, network []int64) {
	for i, id := range checkIDs {
		switch i {
		case 1, 2: // TCP, DNS
			network = append(network, id)
		default: // HTTP, SSL, unreachable HTTP, and any extras
			website = append(website, id)
		}
	}
	if website == nil {
		website = []int64{}
	}
	if network == nil {
		network = []int64{}
	}
	return website, network
}

func repairStatusPage(ctx context.Context, st *store.Store, out *Result) error {
	checks, _, err := st.ListChecks(ctx, store.ListChecksFilter{})
	if err != nil {
		return fmt.Errorf("list checks: %w", err)
	}
	ids := make([]int64, 0, len(checks))
	for _, c := range checks {
		if strings.HasPrefix(c.Name, demoNamePrefix) {
			ids = append(ids, c.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}

	pages, _, err := st.ListStatusPages(ctx, store.ListStatusPagesFilter{})
	if err != nil {
		return fmt.Errorf("list status pages: %w", err)
	}
	needPublish := len(pages) < 3
	if !needPublish {
		def, err := st.GetDefaultStatusPage(ctx)
		if err != nil {
			return err
		}
		if len(def.CheckIDs) == 0 || def.Title == "" || def.Title == "Status" {
			needPublish = true
		}
	}
	if !needPublish {
		return nil
	}
	if err := publishStatusPages(ctx, st, ids); err != nil {
		return err
	}
	out.StatusPage = true
	return nil
}

func markSeeded(ctx context.Context, st *store.Store) error {
	_, err := st.DB.ExecContext(ctx, `
		INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value
	`, settingsKey, settingsVersion)
	if err != nil {
		return fmt.Errorf("mark demo_seeded: %w", err)
	}
	return nil
}

func seedHistory(ctx context.Context, st *store.Store, checkID, agentID int64, d demoCheck, now time.Time) (int, error) {
	n := 0
	sslWarnMsg := fmt.Sprintf("ssl_warn: 12 days remaining (expires %s)", now.Add(12*24*time.Hour).UTC().Format(time.RFC3339))

	// Sparse daily points for the public ~90-day strip (excluding today; dense loop covers recent).
	const dayStripDays = 60
	today := now.Truncate(24 * time.Hour)
	for i := dayStripDays; i >= 1; i-- {
		day := today.Add(-time.Duration(i) * 24 * time.Hour).Add(12 * time.Hour)
		ok := true
		msg := "ok"
		latency := 50 + (i % 9 * 8)
		// A few older "bad" days for texture on the strip.
		if i == 14 || i == 40 {
			ok = false
			msg = "timeout"
			latency = d.TimeoutMs
		} else if d.LeaveWarn && (i == 7 || i == 21 || i <= 3) {
			msg = sslWarnMsg
		}
		inserted, err := st.InsertResult(ctx, store.InsertResultInput{
			ID:        uuid.NewString(),
			CheckID:   checkID,
			AgentID:   agentID,
			OK:        ok,
			LatencyMs: latency,
			Message:   msg,
			CheckedAt: day,
		})
		if err != nil {
			return n, err
		}
		if inserted {
			n++
		}
	}

	const points = 48
	step := 30 * time.Minute
	failStart := now.Add(-6 * time.Hour)
	failEnd := failStart.Add(45 * time.Minute)
	warnStart := now.Add(-3 * time.Hour)

	var lastOK bool
	var lastLatency int
	var lastMsg string
	var lastAt time.Time

	for i := points - 1; i >= 0; i-- {
		at := now.Add(-time.Duration(i) * step)
		ok := true
		msg := "ok"
		latency := 40 + (i%7)*12

		inFailWindow := !at.Before(failStart) && at.Before(failEnd)
		if d.LeaveDown {
			if at.After(now.Add(-50 * time.Minute)) {
				ok = false
				msg = "connection refused"
				latency = 0
			} else if inFailWindow {
				ok = false
				msg = "timeout"
				latency = d.TimeoutMs
			}
		} else if d.LeaveWarn {
			if !at.Before(warnStart) {
				// Recent window: up with SSL warn (latency still plotted; yellow bands in UI).
				ok = true
				msg = sslWarnMsg
			} else if inFailWindow && i%2 == 0 {
				ok = false
				msg = "timeout"
				latency = d.TimeoutMs
			} else if inFailWindow {
				ok = true
				msg = sslWarnMsg
			}
		} else if inFailWindow && i%2 == 0 {
			ok = false
			msg = "timeout"
			latency = d.TimeoutMs
		}

		inserted, err := st.InsertResult(ctx, store.InsertResultInput{
			ID:        uuid.NewString(),
			CheckID:   checkID,
			AgentID:   agentID,
			OK:        ok,
			LatencyMs: latency,
			Message:   msg,
			CheckedAt: at,
		})
		if err != nil {
			return n, err
		}
		if inserted {
			n++
		}
		lastOK, lastLatency, lastMsg, lastAt = ok, latency, msg, at
	}

	if _, _, err := st.UpsertRuntime(ctx, checkID, agentID, lastOK, lastLatency, lastMsg, lastAt, d.FailThreshold); err != nil {
		return n, err
	}
	return n, nil
}
