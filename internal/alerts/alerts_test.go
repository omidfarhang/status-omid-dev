package alerts_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/alerts"
	"github.com/omidfarhang/status-omid-dev/internal/auth"
	"github.com/omidfarhang/status-omid-dev/internal/db"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/scheduler"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

func setupAlertEnv(t *testing.T) (*store.Store, *scheduler.Engine, *alerts.Dispatcher, int64, int64) {
	t.Helper()
	sqlDB, err := db.Open("sqlite://" + filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	ctx := context.Background()
	if err := auth.EnsureLocalAgent(ctx, sqlDB); err != nil {
		t.Fatal(err)
	}
	st := &store.Store{DB: sqlDB}
	disp := &alerts.Dispatcher{Store: st}
	eng := &scheduler.Engine{Store: st, Alerts: disp}
	agentID, err := st.LocalAgentID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	c, err := st.CreateCheck(ctx, store.CreateCheckInput{
		Name:          "probe",
		Type:          models.CheckTypeHTTP,
		Config:        []byte(`{"url":"http://127.0.0.1:1"}`),
		IntervalSec:   60,
		TimeoutMs:     1000,
		FailThreshold: 2,
		AgentIDs:      []int64{agentID},
	})
	if err != nil {
		t.Fatal(err)
	}
	return st, eng, disp, c.ID, agentID
}

func TestWebhookAlertOnDownAndRecovery(t *testing.T) {
	st, eng, _, checkID, agentID := setupAlertEnv(t)
	ctx := context.Background()

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		body, _ := io.ReadAll(r.Body)
		var payload map[string]any
		_ = json.Unmarshal(body, &payload)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	ch, err := st.CreateAlertChannel(ctx, store.CreateAlertChannelInput{
		Type:   models.AlertChannelWebhook,
		Name:   "hook",
		Config: json.RawMessage(`{"url":"` + srv.URL + `"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	enabled := true
	_, err = st.CreateAlertRule(ctx, store.CreateAlertRuleInput{
		Name:        "down-recovery",
		Triggers:    []string{models.TriggerDown, models.TriggerRecovery},
		ChannelIDs:  []int64{ch.ID},
		CooldownSec: 60,
		Enabled:     enabled,
	})
	if err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC()
	if err := eng.IngestOutcome(ctx, checkID, agentID, false, 10, "fail", now); err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 0 {
		t.Fatalf("alert before threshold: hits=%d", hits.Load())
	}
	if err := eng.IngestOutcome(ctx, checkID, agentID, false, 10, "fail", now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected 1 down alert, got %d", hits.Load())
	}
	// Duplicate storm: still down should not re-fire for same incident.
	if err := eng.IngestOutcome(ctx, checkID, agentID, false, 10, "fail", now.Add(2*time.Second)); err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected dedupe, hits=%d", hits.Load())
	}
	if err := eng.IngestOutcome(ctx, checkID, agentID, true, 10, "ok", now.Add(3*time.Second)); err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 2 {
		t.Fatalf("expected recovery alert, hits=%d", hits.Load())
	}
}

func TestMuteSuppressesAlerts(t *testing.T) {
	st, eng, _, checkID, agentID := setupAlertEnv(t)
	ctx := context.Background()

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	ch, err := st.CreateAlertChannel(ctx, store.CreateAlertChannelInput{
		Type:   models.AlertChannelWebhook,
		Name:   "hook",
		Config: json.RawMessage(`{"url":"` + srv.URL + `"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.CreateAlertRule(ctx, store.CreateAlertRuleInput{
		Name:       "down",
		Triggers:   []string{models.TriggerDown},
		ChannelIDs: []int64{ch.ID},
		Enabled:    true,
	})
	if err != nil {
		t.Fatal(err)
	}

	until := time.Now().UTC().Add(time.Hour)
	if err := st.SetMuteUntil(ctx, checkID, &until); err != nil {
		t.Fatal(err)
	}
	_ = eng.ReevaluateCheck(ctx, checkID)
	c, _ := st.GetCheck(ctx, checkID)
	if c.State != models.StateMaintenance {
		t.Fatalf("state=%s want maintenance", c.State)
	}

	now := time.Now().UTC()
	for i := 0; i < 3; i++ {
		if err := eng.IngestOutcome(ctx, checkID, agentID, false, 10, "fail", now.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	if hits.Load() != 0 {
		t.Fatalf("muted check should not alert, hits=%d", hits.Load())
	}
	c, _ = st.GetCheck(ctx, checkID)
	if c.State != models.StateMaintenance {
		t.Fatalf("muted state=%s", c.State)
	}
}

func TestMaintenanceWindowSuppressesAlerts(t *testing.T) {
	st, eng, _, checkID, agentID := setupAlertEnv(t)
	ctx := context.Background()

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	ch, err := st.CreateAlertChannel(ctx, store.CreateAlertChannelInput{
		Type:   models.AlertChannelWebhook,
		Name:   "hook",
		Config: json.RawMessage(`{"url":"` + srv.URL + `"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.CreateAlertRule(ctx, store.CreateAlertRuleInput{
		Name:       "down",
		Triggers:   []string{models.TriggerDown},
		ChannelIDs: []int64{ch.ID},
		Enabled:    true,
	})
	if err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC()
	_, err = st.CreateMaintenanceWindow(ctx, store.CreateMaintenanceWindowInput{
		Title:    "window",
		StartsAt: now.Add(-time.Minute),
		EndsAt:   now.Add(time.Hour),
		Timezone: "UTC",
		Enabled:  true,
		CheckIDs: []int64{checkID},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = eng.ReevaluateCheck(ctx, checkID)
	c, _ := st.GetCheck(ctx, checkID)
	if c.State != models.StateMaintenance {
		t.Fatalf("state=%s want maintenance", c.State)
	}

	for i := 0; i < 3; i++ {
		if err := eng.IngestOutcome(ctx, checkID, agentID, false, 10, "fail", now.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	if hits.Load() != 0 {
		t.Fatalf("windowed check should not alert, hits=%d", hits.Load())
	}
}

func TestRedactSMTPPassword(t *testing.T) {
	ch := models.AlertChannel{
		Type:       models.AlertChannelSMTP,
		ConfigJSON: `{"host":"smtp.example","password":"secret","from":"a@b.c","to":["x@y.z"]}`,
	}
	out := alerts.RedactChannelConfig(ch)
	var m map[string]any
	if err := json.Unmarshal([]byte(out.ConfigJSON), &m); err != nil {
		t.Fatal(err)
	}
	if m["password"] != "" {
		t.Fatalf("password not redacted: %#v", m["password"])
	}
	if m["password_set"] != true {
		t.Fatalf("expected password_set")
	}
}
