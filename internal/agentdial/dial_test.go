package agentdial

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/omidfarhang/status-omid-dev/agent/controlserver"
	agentstore "github.com/omidfarhang/status-omid-dev/agent/store"
	"github.com/omidfarhang/status-omid-dev/internal/auth"
	"github.com/omidfarhang/status-omid-dev/internal/db"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/scheduler"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

func TestWsBackoff(t *testing.T) {
	if got := wsBackoff(1); got != time.Second {
		t.Fatalf("got %s", got)
	}
	if got := wsBackoff(3); got != 15*time.Second {
		t.Fatalf("prefer-http floor got %s", got)
	}
}

func waitAddr(t *testing.T, srv *controlserver.Server) string {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if addr := srv.Addr(); addr != "" {
			return addr
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("control server did not bind")
	return ""
}

func TestMainToAgentHTTPConfigAndResultPull(t *testing.T) {
	ctx := context.Background()

	sqlDB, err := db.Open("sqlite://" + filepath.Join(t.TempDir(), "main.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := auth.EnsureLocalAgent(ctx, sqlDB); err != nil {
		t.Fatal(err)
	}
	mainStore := &store.Store{DB: sqlDB}
	eng := &scheduler.Engine{Store: mainStore}

	placeholder := "127.0.0.1:1"
	agent, err := mainStore.CreateAgent(ctx, store.CreateAgentInput{
		Name:             "inbound-edge",
		ControlDirection: models.ControlDirectionMainToAgent,
		ControlAddress:   &placeholder,
	})
	if err != nil {
		t.Fatal(err)
	}
	secret, err := mainStore.GetAgentTokenSecret(ctx, agent.ID)
	if err != nil || secret == "" {
		t.Fatalf("token secret: %q err=%v", secret, err)
	}

	agentLocal, err := agentstore.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = agentLocal.Close() })

	ctrl, err := controlserver.New("127.0.0.1:0", secret, "edge-1", agentLocal)
	if err != nil {
		t.Fatal(err)
	}
	httpsHealthy := true
	healthSettings, err := mainStore.UpdateAgentHealthSettings(ctx, agent.ID, models.AgentHealthSettings{
		AgentHealthConfig: models.AgentHealthConfig{HTTPSURL: "https://example.test/"},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctrl.Health = func() *models.AgentHealthSample {
		config, err := agentLocal.HealthConfig(ctx)
		if err != nil || config == nil {
			return nil
		}
		return &models.AgentHealthSample{ConfigRevision: config.Revision, SampledAt: time.Now(), HTTPS: &httpsHealthy}
	}
	ctrlCtx, ctrlCancel := context.WithCancel(ctx)
	defer ctrlCancel()
	go ctrl.Start(ctrlCtx)
	addr := waitAddr(t, ctrl)

	if _, err := mainStore.UpdateAgent(ctx, agent.ID, store.UpdateAgentInput{
		Name:             agent.Name,
		LabelsJSON:       agent.LabelsJSON,
		ControlDirection: models.ControlDirectionMainToAgent,
		ControlAddress:   &addr,
	}); err != nil {
		t.Fatal(err)
	}

	check, err := mainStore.CreateCheck(ctx, store.CreateCheckInput{
		Name:          "edge-tcp",
		Type:          models.CheckTypeTCP,
		Config:        []byte(`{"host":"127.0.0.1","port":9}`),
		IntervalSec:   60,
		TimeoutMs:     500,
		FailThreshold: 1,
		AgentIDs:      []int64{agent.ID},
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := agentLocal.InsertResult(ctx, agentstore.Result{
		ID: "edge-result-1", CheckID: check.ID, OK: false, Message: "refused", CheckedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}

	mgr := New(mainStore, eng)
	wctx, wcancel := context.WithCancel(ctx)
	defer wcancel()
	w := &worker{
		mgr:      mgr,
		agentID:  agent.ID,
		cancel:   wcancel,
		configCh: make(chan struct{}, 1),
		httpWake: make(chan struct{}, 1),
	}
	w.updateTarget(addr, secret)

	if err := w.httpPushConfig(wctx); err != nil {
		t.Fatalf("push config: %v", err)
	}
	health, err := agentLocal.HealthConfig(ctx)
	if err != nil || health == nil || health.Revision != healthSettings.Revision || health.HTTPSURL != "https://example.test/" {
		t.Fatalf("health settings did not reach the agent: %#v, %v", health, err)
	}
	ver, err := agentLocal.ConfigVersion(ctx)
	if err != nil || ver < 1 {
		t.Fatalf("agent config version=%d err=%v", ver, err)
	}
	checks, err := agentLocal.ListChecks(ctx)
	if err != nil || len(checks) != 1 || checks[0].ID != check.ID {
		t.Fatalf("agent checks=%#v err=%v", checks, err)
	}

	if err := w.httpPullResults(wctx); err != nil {
		t.Fatalf("pull results: %v", err)
	}
	targets, err := mainStore.AgentHealthTargets(ctx, time.Now().Add(-time.Minute))
	if err != nil || len(targets) != 1 || targets[0].ID != agent.ID || targets[0].Sample.HTTPS == nil || !*targets[0].Sample.HTTPS {
		t.Fatalf("HTTP fallback did not record agent health: %#v, %v", targets, err)
	}
	pending, err := agentLocal.ListPending(ctx, 10)
	if err != nil || len(pending) != 0 {
		t.Fatalf("pending after ack=%#v err=%v", pending, err)
	}
	rows, err := mainStore.ListResultsForCheck(ctx, check.ID, 10)
	if err != nil || len(rows) != 1 || rows[0].ID != "edge-result-1" {
		t.Fatalf("main results=%#v err=%v", rows, err)
	}

	got, err := mainStore.GetAgent(ctx, agent.ID)
	if err != nil || !got.Online {
		t.Fatalf("agent online after dial contact: %#v err=%v", got, err)
	}
}
