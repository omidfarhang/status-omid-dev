package agentws

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/google/uuid"
	"github.com/omidfarhang/status-omid-dev/internal/auth"
	"github.com/omidfarhang/status-omid-dev/internal/db"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/scheduler"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

func newTestHub(t *testing.T) (*Hub, *store.Store, *scheduler.Engine) {
	t.Helper()
	sqlDB, err := db.Open("sqlite://" + filepath.Join(t.TempDir(), "hub.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	ctx := context.Background()
	if err := auth.EnsureLocalAgent(ctx, sqlDB); err != nil {
		t.Fatal(err)
	}
	st := &store.Store{DB: sqlDB}
	eng := &scheduler.Engine{Store: st}
	return New(st, eng), st, eng
}

func TestHubRegisterReplacesPreviousConn(t *testing.T) {
	hub, _, _ := newTestHub(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		c := &Conn{AgentID: 99, WS: conn}
		hub.Register(c)
		// Hold until client disconnects.
		_, _, _ = conn.Read(r.Context())
		hub.Unregister(c)
		_ = conn.Close(websocket.StatusNormalClosure, "")
	}))
	t.Cleanup(srv.Close)

	wsURL := "ws" + srv.URL[len("http"):]
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	first, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer first.CloseNow()

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		hub.mu.Lock()
		_, ok := hub.conns[99]
		hub.mu.Unlock()
		if ok {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	second, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer second.CloseNow()

	// First socket should be closed with going-away when replaced.
	readCtx, readCancel := context.WithTimeout(ctx, time.Second)
	defer readCancel()
	_, _, err = first.Read(readCtx)
	if err == nil {
		t.Fatal("expected first connection to be closed after replace")
	}

	hub.mu.Lock()
	defer hub.mu.Unlock()
	if len(hub.conns) != 1 {
		t.Fatalf("conns=%d", len(hub.conns))
	}
}

func TestHubPushConfigAppliesSnapshot(t *testing.T) {
	hub, st, _ := newTestHub(t)
	ctx := context.Background()

	agent, err := st.CreateAgent(ctx, store.CreateAgentInput{
		Name:             "push-edge",
		ControlDirection: models.ControlDirectionAgentToMain,
	})
	if err != nil {
		t.Fatal(err)
	}
	check, err := st.CreateCheck(ctx, store.CreateCheckInput{
		Name:          "http",
		Type:          models.CheckTypeHTTP,
		Config:        []byte(`{"url":"http://127.0.0.1:9"}`),
		IntervalSec:   60,
		TimeoutMs:     500,
		FailThreshold: 1,
		AgentIDs:      []int64{agent.ID},
	})
	if err != nil {
		t.Fatal(err)
	}

	ready := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		c := &Conn{AgentID: agent.ID, WS: ws}
		hub.Register(c)
		close(ready)
		defer hub.Unregister(c)
		// Block until the dialing client closes (hub writes go to that peer).
		_, _, _ = ws.Read(r.Context())
		_ = ws.Close(websocket.StatusNormalClosure, "")
	}))
	t.Cleanup(srv.Close)

	wsURL := "ws" + srv.URL[len("http"):]
	dialCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(dialCtx, wsURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()

	select {
	case <-ready:
	case <-time.After(time.Second):
		t.Fatal("agent conn not registered")
	}

	hub.mu.Lock()
	c := hub.conns[agent.ID]
	hub.mu.Unlock()
	if c == nil {
		t.Fatal("missing hub conn")
	}
	if err := c.sendSnapshot(ctx, true); err != nil {
		t.Fatal(err)
	}

	var updated, snap Message
	if err := wsjson.Read(dialCtx, conn, &updated); err != nil {
		t.Fatalf("updated: %v", err)
	}
	if err := wsjson.Read(dialCtx, conn, &snap); err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if updated.Type != TypeConfigUpdated || snap.Type != TypeConfigSnapshot {
		t.Fatalf("updated=%q snap=%q", updated.Type, snap.Type)
	}
	if len(snap.Checks) != 1 || snap.Checks[0].ID != check.ID {
		t.Fatalf("snapshot checks %#v want check %d", snap.Checks, check.ID)
	}

	// Unforced push with same version is a no-op (no extra frames).
	if err := c.sendSnapshot(ctx, false); err != nil {
		t.Fatal(err)
	}
	idleCtx, idleCancel := context.WithTimeout(ctx, 80*time.Millisecond)
	defer idleCancel()
	var extra Message
	if err := wsjson.Read(idleCtx, conn, &extra); err == nil {
		t.Fatalf("unexpected extra message %#v", extra)
	}
}

func TestIngestOneResultAckAndReplayIdempotent(t *testing.T) {
	_, st, eng := newTestHub(t)
	ctx := context.Background()

	agent, err := st.CreateAgent(ctx, store.CreateAgentInput{
		Name:             "ingest",
		ControlDirection: models.ControlDirectionAgentToMain,
	})
	if err != nil {
		t.Fatal(err)
	}
	check, err := st.CreateCheck(ctx, store.CreateCheckInput{
		Name:          "tcp",
		Type:          models.CheckTypeTCP,
		Config:        []byte(`{"host":"127.0.0.1","port":9}`),
		IntervalSec:   60,
		TimeoutMs:     500,
		FailThreshold: 2,
		AgentIDs:      []int64{agent.ID},
	})
	if err != nil {
		t.Fatal(err)
	}

	ok := false
	checked := time.Now().UTC()
	id := uuid.NewString()
	msg := Message{
		Type: TypeResult, ID: id, CheckID: check.ID, OK: &ok, LatencyMs: 4, Message: "fail", CheckedAt: &checked,
	}
	acked, err := ingestOneResult(ctx, eng, agent.ID, msg)
	if err != nil || len(acked) != 1 || acked[0] != id {
		t.Fatalf("acked=%v err=%v", acked, err)
	}
	// Replay same UUID must succeed without inventing a second row.
	acked, err = ingestOneResult(ctx, eng, agent.ID, msg)
	if err != nil || len(acked) != 1 {
		t.Fatalf("replay acked=%v err=%v", acked, err)
	}
	rows, err := st.ListResultsForCheck(ctx, check.ID, 10)
	if err != nil || len(rows) != 1 {
		t.Fatalf("rows=%d err=%v", len(rows), err)
	}
}

func TestMessageJSONRoundTrip(t *testing.T) {
	ok := true
	now := time.Now().UTC().Truncate(time.Millisecond)
	sp := models.DefaultAgentStatusPageConfig()
	msg := Message{
		Type:          TypeConfigSnapshot,
		ConfigVersion: 3,
		Checks:        []models.Check{{ID: 1, Name: "n", Type: models.CheckTypeHTTP}},
		StatusPage:    &sp,
		ID:            "rid",
		CheckID:       1,
		OK:            &ok,
		CheckedAt:     &now,
		Acked:         []string{"a"},
	}
	b, err := json.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	var got Message
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got.Type != TypeConfigSnapshot || got.ConfigVersion != 3 || got.ID != "rid" || got.OK == nil || !*got.OK {
		t.Fatalf("got %#v", got)
	}
}
