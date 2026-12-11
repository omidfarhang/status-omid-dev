package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/omidfarhang/status-omid-dev/agent/store"
	"github.com/omidfarhang/status-omid-dev/internal/agentws"
	"github.com/omidfarhang/status-omid-dev/internal/models"
)

func openAgentStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestNewRequiresURLAndToken(t *testing.T) {
	st := openAgentStore(t)
	if _, err := New("", "tok", "v", st); err == nil {
		t.Fatal("expected empty URL error")
	}
	if _, err := New("http://127.0.0.1:8080", "", "v", st); err == nil {
		t.Fatal("expected empty token error")
	}
	if _, err := New("ftp://example", "tok", "v", st); err == nil {
		t.Fatal("expected scheme error")
	}
	c, err := New("http://example.com/status/", "tok", "", st)
	if err != nil {
		t.Fatal(err)
	}
	if c.Version != "dev" {
		t.Fatalf("version=%q", c.Version)
	}
	if c.wsURL != "ws://example.com/status/agent/ws" {
		t.Fatalf("wsURL=%q", c.wsURL)
	}
}

func TestWsBackoff(t *testing.T) {
	cases := []struct {
		failures int
		want     time.Duration
	}{
		{0, time.Second},
		{1, time.Second},
		{2, 2 * time.Second},
		{3, 15 * time.Second}, // prefer HTTP floor
		{10, 30 * time.Second},
	}
	for _, tc := range cases {
		if got := wsBackoff(tc.failures); got != tc.want {
			t.Fatalf("failures=%d got %s want %s", tc.failures, got, tc.want)
		}
	}
}

func TestHandleWSConfigAndAck(t *testing.T) {
	ctx := context.Background()
	st := openAgentStore(t)
	c, err := New("http://127.0.0.1:9", "tok", "test", st)
	if err != nil {
		t.Fatal(err)
	}

	var configHits, statusHits atomic.Int32
	var healthRevision string
	c.OnConfig = func() { configHits.Add(1) }
	c.OnStatusPage = func(models.AgentStatusPageConfig) { statusHits.Add(1) }
	c.OnHealthConfig = func(config *models.AgentHealthConfig) { healthRevision = config.Revision }

	sp := models.DefaultAgentStatusPageConfig()
	sp.Enabled = true
	sp.Title = "Edge"
	checked := time.Now().UTC()
	if err := st.InsertResult(ctx, store.Result{
		ID: "r-pending", CheckID: 7, OK: true, LatencyMs: 3, Message: "ok", CheckedAt: checked,
	}); err != nil {
		t.Fatal(err)
	}

	snap, err := json.Marshal(agentws.Message{
		Type:          agentws.TypeConfigSnapshot,
		ConfigVersion: 4,
		Checks: []models.Check{{
			ID: 7, Name: "tcp", Type: models.CheckTypeTCP,
			ConfigJSON: `{"host":"127.0.0.1","port":9}`, IntervalSec: 30, TimeoutMs: 500,
		}},
		StatusPage:   &sp,
		HealthConfig: &models.AgentHealthConfig{Scope: "container", Filesystems: []string{"/data"}, Revision: "test-health"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.handleWSMessage(ctx, snap); err != nil {
		t.Fatal(err)
	}
	if configHits.Load() != 1 || statusHits.Load() != 1 {
		t.Fatalf("callbacks config=%d status=%d", configHits.Load(), statusHits.Load())
	}
	health, err := st.HealthConfig(ctx)
	if err != nil || health == nil || health.Revision != healthRevision || health.Scope != "container" {
		t.Fatalf("health config=%#v callback revision=%q err=%v", health, healthRevision, err)
	}
	ver, err := st.ConfigVersion(ctx)
	if err != nil || ver != 4 {
		t.Fatalf("version=%d err=%v", ver, err)
	}
	checks, err := st.ListChecks(ctx)
	if err != nil || len(checks) != 1 || checks[0].ID != 7 {
		t.Fatalf("checks=%#v err=%v", checks, err)
	}

	ack, err := json.Marshal(agentws.Message{Type: agentws.TypeAck, Acked: []string{"r-pending"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.handleWSMessage(ctx, ack); err != nil {
		t.Fatal(err)
	}
	pending, err := st.ListPending(ctx, 10)
	if err != nil || len(pending) != 0 {
		t.Fatalf("pending after ack=%#v err=%v", pending, err)
	}
}

func TestHTTPConfigRefreshesCachedPublicURL(t *testing.T) {
	ctx := context.Background()
	st := openAgentStore(t)
	page := models.DefaultAgentStatusPageConfig()
	if err := st.ApplySnapshot(ctx, 1, nil, page, nil); err != nil {
		t.Fatal(err)
	}
	page.MainPublicURL = "https://public.example"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("since") == "1" {
			_ = json.NewEncoder(w).Encode(configResponse{Unchanged: true, ConfigVersion: 1})
			return
		}
		_ = json.NewEncoder(w).Encode(configResponse{ConfigVersion: 1, StatusPage: page})
	}))
	t.Cleanup(srv.Close)
	client, err := New(srv.URL, "test-token", "test", st)
	if err != nil {
		t.Fatal(err)
	}
	if err := client.httpPollConfig(ctx); err != nil {
		t.Fatal(err)
	}
	cached, err := st.StatusPageConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if cached.MainPublicURL != page.MainPublicURL {
		t.Fatalf("cached public URL = %q, want %q", cached.MainPublicURL, page.MainPublicURL)
	}
}

func TestHTTPFlushReplayAfterFailure(t *testing.T) {
	ctx := context.Background()
	st := openAgentStore(t)

	var flushCalls atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/agent/heartbeat", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret" {
			http.Error(w, "unauth", http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/agent/config", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"config_version": 1,
			"checks": []models.Check{{
				ID: 1, Name: "tcp", Type: models.CheckTypeTCP,
				ConfigJSON: `{"host":"127.0.0.1","port":9}`, IntervalSec: 60, TimeoutMs: 500,
			}},
			"status_page": models.DefaultAgentStatusPageConfig(),
		})
	})
	mux.HandleFunc("/agent/results", func(w http.ResponseWriter, r *http.Request) {
		n := flushCalls.Add(1)
		var body resultsRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode results: %v", err)
			http.Error(w, "bad", http.StatusBadRequest)
			return
		}
		if len(body.Results) != 1 || body.Results[0].ID != "replay-me" {
			t.Errorf("unexpected results %#v", body.Results)
		}
		if n == 1 {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(resultsResponse{Acked: []string{"replay-me"}})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	c, err := New(srv.URL, "secret", "test", st)
	if err != nil {
		t.Fatal(err)
	}
	c.HTTP = srv.Client()

	if err := st.InsertResult(ctx, store.Result{
		ID: "replay-me", CheckID: 1, OK: false, Message: "down", CheckedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}

	if err := c.httpFlushResults(ctx); err == nil {
		t.Fatal("expected first flush to fail")
	}
	pending, err := st.ListPending(ctx, 10)
	if err != nil || len(pending) != 1 {
		t.Fatalf("pending after fail=%#v err=%v", pending, err)
	}

	if err := c.httpFlushResults(ctx); err != nil {
		t.Fatalf("replay flush: %v", err)
	}
	pending, err = st.ListPending(ctx, 10)
	if err != nil || len(pending) != 0 {
		t.Fatalf("pending after replay=%#v err=%v", pending, err)
	}
	if flushCalls.Load() != 2 {
		t.Fatalf("flushCalls=%d", flushCalls.Load())
	}
}

func TestWSConfigApplyAndResultReplay(t *testing.T) {
	ctx := context.Background()
	st := openAgentStore(t)

	var resultVisits atomic.Int32
	ackOnSecond := make(chan struct{})

	mux := http.NewServeMux()
	mux.HandleFunc("/agent/ws", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			http.Error(w, "unauth", http.StatusUnauthorized)
			return
		}
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		defer conn.CloseNow()

		var hello agentws.Message
		if err := wsjson.Read(r.Context(), conn, &hello); err != nil {
			return
		}
		if hello.Type != agentws.TypeHello {
			t.Errorf("hello type=%q", hello.Type)
			return
		}
		sp := models.DefaultAgentStatusPageConfig()
		if err := wsjson.Write(r.Context(), conn, agentws.Message{
			Type:          agentws.TypeConfigSnapshot,
			ConfigVersion: 2,
			Checks: []models.Check{{
				ID: 42, Name: "tcp", Type: models.CheckTypeTCP,
				ConfigJSON: `{"host":"127.0.0.1","port":9}`, IntervalSec: 30, TimeoutMs: 500,
			}},
			StatusPage: &sp,
		}); err != nil {
			return
		}

		for {
			var msg agentws.Message
			if err := wsjson.Read(r.Context(), conn, &msg); err != nil {
				return
			}
			if msg.Type != agentws.TypeResult {
				continue
			}
			n := resultVisits.Add(1)
			if n == 1 {
				// Drop without ack so the client must replay on reconnect.
				_ = conn.Close(websocket.StatusGoingAway, "drop")
				close(ackOnSecond)
				return
			}
			if err := wsjson.Write(r.Context(), conn, agentws.Message{
				Type:  agentws.TypeAck,
				Acked: []string{msg.ID},
			}); err != nil {
				return
			}
			// Keep socket open briefly so flushWS can observe the ack.
			time.Sleep(80 * time.Millisecond)
			return
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	c, err := New(srv.URL, "tok", "ws-test", st)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.InsertResult(ctx, store.Result{
		ID: "ws-r1", CheckID: 42, OK: true, LatencyMs: 1, Message: "ok", CheckedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}

	sessionCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	connected, err := c.serveWS(sessionCtx)
	if !connected {
		t.Fatalf("first session connected=%v err=%v", connected, err)
	}
	select {
	case <-ackOnSecond:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for first result drop")
	}

	pending, err := st.ListPending(ctx, 10)
	if err != nil || len(pending) != 1 || pending[0].ID != "ws-r1" {
		t.Fatalf("expected unacked replay candidate, got %#v err=%v", pending, err)
	}
	checks, err := st.ListChecks(ctx)
	if err != nil || len(checks) != 1 || checks[0].ID != 42 {
		t.Fatalf("config not applied: %#v err=%v", checks, err)
	}

	sessionCtx2, cancel2 := context.WithTimeout(ctx, 3*time.Second)
	defer cancel2()
	connected, err = c.serveWS(sessionCtx2)
	if !connected {
		t.Fatalf("reconnect connected=%v err=%v", connected, err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		pending, err = st.ListPending(ctx, 10)
		if err != nil {
			t.Fatal(err)
		}
		if len(pending) == 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(pending) != 0 {
		t.Fatalf("pending after reconnect replay=%#v", pending)
	}
	if resultVisits.Load() < 2 {
		t.Fatalf("resultVisits=%d want >=2", resultVisits.Load())
	}
}
