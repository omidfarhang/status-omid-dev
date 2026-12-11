package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/google/uuid"
	"github.com/omidfarhang/status-omid-dev/internal/agentws"
	"github.com/omidfarhang/status-omid-dev/internal/api"
	"github.com/omidfarhang/status-omid-dev/internal/auth"
	"github.com/omidfarhang/status-omid-dev/internal/config"
	"github.com/omidfarhang/status-omid-dev/internal/db"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/scheduler"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

func newAgentProtocolServer(t *testing.T) (http.Handler, *store.Store, *scheduler.Engine) {
	t.Helper()
	sqlDB, err := db.Open("sqlite://" + filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	ctx := context.Background()
	if err := auth.EnsureLocalAgent(ctx, sqlDB); err != nil {
		t.Fatal(err)
	}

	authStore := &auth.Store{DB: sqlDB, SessionTTL: time.Hour}
	dataStore := &store.Store{DB: sqlDB}
	eng := &scheduler.Engine{Store: dataStore}
	hub := agentws.New(dataStore, eng)
	srv := &api.Server{
		Cfg: config.Config{
			CookieName:    "status_session",
			SessionTTL:    time.Hour,
			PublicURL:     "http://localhost:8080",
			RetentionDays: 30,
		},
		DB:        sqlDB,
		Auth:      authStore,
		Store:     dataStore,
		Scheduler: eng,
		AgentHub:  hub,
	}
	return srv.NewRouter(), dataStore, eng
}

func TestAgentHTTPConfigHeartbeatResults(t *testing.T) {
	h, st, _ := newAgentProtocolServer(t)
	ctx := context.Background()

	agent, err := st.CreateAgent(ctx, store.CreateAgentInput{Name: "edge", ControlDirection: models.ControlDirectionAgentToMain})
	if err != nil {
		t.Fatal(err)
	}
	token := agent.Token
	localID, err := st.LocalAgentID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	check, err := st.CreateCheck(ctx, store.CreateCheckInput{
		Name:        "http-probe",
		Type:        models.CheckTypeHTTP,
		Config:      []byte(`{"url":"http://127.0.0.1:9"}`),
		IntervalSec: 60,
		TimeoutMs:   1000,
		// Threshold 2: a second *counted* failure would flip to down; a duplicate must not.
		FailThreshold: 2,
		AgentIDs:      []int64{agent.ID, localID},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Unauthorized without bearer.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/agent/config", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("config unauth: %d", rec.Code)
	}

	// Heartbeat → online + version.
	rec = httptest.NewRecorder()
	dnsHealthy := true
	heartbeat, err := json.Marshal(map[string]any{"version": "0.1.0", "health": models.AgentHealthSample{
		SampledAt: time.Now(), DNS: &dnsHealthy,
	}})
	if err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest(http.MethodPost, "/agent/heartbeat", bytes.NewReader(heartbeat))
	req.Header.Set("Authorization", "Bearer "+token)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("heartbeat: %d %s", rec.Code, rec.Body.String())
	}
	got, err := st.GetAgent(ctx, agent.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Online || got.Version == nil || *got.Version != "0.1.0" {
		t.Fatalf("agent after heartbeat: %#v", got)
	}
	assertAgentDNSHealthy(t, ctx, st, agent.ID)

	// Config returns assigned checks.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/agent/config", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("config: %d %s", rec.Code, rec.Body.String())
	}
	var snap store.AgentConfigSnapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil {
		t.Fatal(err)
	}
	if snap.ConfigVersion < 1 || len(snap.Checks) != 1 || snap.Checks[0].ID != check.ID {
		t.Fatalf("snapshot: %#v", snap)
	}

	// since= short-circuit when unchanged.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/agent/config?since="+strconv.FormatInt(snap.ConfigVersion, 10), nil)
	req.Header.Set("Authorization", "Bearer "+token)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("config since: %d", rec.Code)
	}
	var short map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &short)
	if short["unchanged"] != true {
		t.Fatalf("expected unchanged, got %#v", short)
	}

	// Results batch + duplicate UUID ignored (no second state flip).
	rid := uuid.NewString()
	now := time.Now().UTC()
	payload, _ := json.Marshal(map[string]any{
		"results": []map[string]any{{
			"id":         rid,
			"check_id":   check.ID,
			"ok":         false,
			"latency_ms": 5,
			"message":    "fail",
			"checked_at": now,
		}},
	})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/agent/results", bytes.NewReader(payload))
	req.Header.Set("Authorization", "Bearer "+token)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("results: %d %s", rec.Code, rec.Body.String())
	}
	var ack map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &ack)
	acked, _ := ack["acked"].([]any)
	if len(acked) != 1 || acked[0] != rid {
		t.Fatalf("acked: %#v", ack)
	}

	c, err := st.GetCheck(ctx, check.ID)
	if err != nil {
		t.Fatal(err)
	}
	if c.State == models.StateDown {
		t.Fatalf("single failure with threshold 2 must not be down, got %s", c.State)
	}
	stateAfterFirst := c.State

	// Duplicate replay — must ack again but not count toward threshold / flip state.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/agent/results", bytes.NewReader(payload))
	req.Header.Set("Authorization", "Bearer "+token)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("dup results: %d %s", rec.Code, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &ack)
	acked, _ = ack["acked"].([]any)
	if len(acked) != 1 || acked[0] != rid {
		t.Fatalf("dup acked: %#v", ack)
	}

	c, err = st.GetCheck(ctx, check.ID)
	if err != nil {
		t.Fatal(err)
	}
	if c.State != stateAfterFirst {
		t.Fatalf("duplicate UUID flipped state %s → %s", stateAfterFirst, c.State)
	}
	if c.State == models.StateDown {
		t.Fatal("duplicate must not flip check to down")
	}
	results, err := st.ListResultsForCheck(ctx, check.ID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result after duplicate, got %d", len(results))
	}
}

func TestAgentHTTPRejectsUnassignedResult(t *testing.T) {
	h, st, _ := newAgentProtocolServer(t)
	ctx := context.Background()

	agent, err := st.CreateAgent(ctx, store.CreateAgentInput{Name: "edge-unassigned", ControlDirection: models.ControlDirectionAgentToMain})
	if err != nil {
		t.Fatal(err)
	}
	localID, err := st.LocalAgentID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	check, err := st.CreateCheck(ctx, store.CreateCheckInput{
		Name:          "local-only",
		Type:          models.CheckTypeHTTP,
		Config:        []byte(`{"url":"http://127.0.0.1:9"}`),
		IntervalSec:   60,
		TimeoutMs:     1000,
		FailThreshold: 1,
		AgentIDs:      []int64{localID},
	})
	if err != nil {
		t.Fatal(err)
	}

	payload, _ := json.Marshal(map[string]any{
		"results": []map[string]any{{
			"id":         uuid.NewString(),
			"check_id":   check.ID,
			"ok":         true,
			"latency_ms": 1,
			"message":    "ok",
			"checked_at": time.Now().UTC(),
		}},
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/agent/results", bytes.NewReader(payload))
	req.Header.Set("Authorization", "Bearer "+agent.Token)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestAgentWSHelloSnapshot(t *testing.T) {
	h, st, _ := newAgentProtocolServer(t)
	ctx := context.Background()

	agent, err := st.CreateAgent(ctx, store.CreateAgentInput{Name: "ws-edge", ControlDirection: models.ControlDirectionAgentToMain})
	if err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	wsURL := "ws" + srv.URL[len("http"):] + "/agent/ws"
	dialCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	conn, _, err := websocket.Dial(dialCtx, wsURL, &websocket.DialOptions{
		HTTPHeader: http.Header{"Authorization": []string{"Bearer " + agent.Token}},
	})
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.CloseNow()

	dnsHealthy := true
	if err := wsjson.Write(dialCtx, conn, agentws.Message{Type: agentws.TypeHello, Version: "ws-1",
		Health: &models.AgentHealthSample{SampledAt: time.Now(), DNS: &dnsHealthy},
	}); err != nil {
		t.Fatalf("hello: %v", err)
	}

	var updated, snap agentws.Message
	if err := wsjson.Read(dialCtx, conn, &updated); err != nil {
		t.Fatalf("read updated: %v", err)
	}
	if updated.Type != agentws.TypeConfigUpdated {
		t.Fatalf("first msg type = %q", updated.Type)
	}
	if err := wsjson.Read(dialCtx, conn, &snap); err != nil {
		t.Fatalf("read snapshot: %v", err)
	}
	if snap.Type != agentws.TypeConfigSnapshot {
		t.Fatalf("second msg type = %q", snap.Type)
	}

	got, err := st.GetAgent(ctx, agent.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Online || got.Version == nil || *got.Version != "ws-1" {
		t.Fatalf("agent after hello: %#v", got)
	}
	assertAgentDNSHealthy(t, ctx, st, agent.ID)
}

func assertAgentDNSHealthy(t *testing.T, ctx context.Context, st *store.Store, agentID int64) {
	t.Helper()
	targets, err := st.AgentHealthTargets(ctx, time.Now().Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range targets {
		if target.ID == agentID && target.Sample.DNS != nil && *target.Sample.DNS {
			return
		}
	}
	t.Fatal("health sample was not recorded")
}
