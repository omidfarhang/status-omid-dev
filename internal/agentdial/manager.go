// Package agentdial dials remote agents that use main→agent control direction.
package agentdial

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/omidfarhang/status-omid-dev/internal/agentws"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/scheduler"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

const (
	heartbeatInterval = 15 * time.Second
	httpPollInterval  = 30 * time.Second
	wsDialTimeout     = 15 * time.Second
	writeTimeout      = 10 * time.Second
	wsFailPreferHTTP  = 3
	reconcileInterval = 10 * time.Second
)

// Manager maintains outbound control sessions to main→agent remotes (leader-only).
type Manager struct {
	Store     *store.Store
	Scheduler *scheduler.Engine
	HTTP      *http.Client

	mu      sync.Mutex
	workers map[int64]*worker
}

// New creates a dial manager and registers for config-change notifications.
func New(st *store.Store, eng *scheduler.Engine) *Manager {
	m := &Manager{
		Store:     st,
		Scheduler: eng,
		HTTP:      &http.Client{Timeout: 30 * time.Second},
		workers:   make(map[int64]*worker),
	}
	if eng != nil {
		eng.OnChange(m.NotifyConfigChange)
	}
	return m
}

// Start reconciles dial workers until ctx is cancelled.
func (m *Manager) Start(ctx context.Context) {
	m.reconcile(ctx)
	ticker := time.NewTicker(reconcileInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			m.stopAll()
			return
		case <-ticker.C:
			m.reconcile(ctx)
		}
	}
}

// NotifyConfigChange wakes workers to push fresh snapshots.
func (m *Manager) NotifyConfigChange() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, w := range m.workers {
		w.wakeConfig()
	}
}

func (m *Manager) stopAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, w := range m.workers {
		w.cancel()
		delete(m.workers, id)
	}
}

func (m *Manager) reconcile(ctx context.Context) {
	agents, err := m.Store.ListMainToAgentAgents(ctx)
	if err != nil {
		log.Printf("agentdial: list agents: %v", err)
		return
	}
	want := make(map[int64]models.Agent, len(agents))
	for _, a := range agents {
		want[a.ID] = a
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	for id, w := range m.workers {
		a, ok := want[id]
		if !ok {
			w.cancel()
			delete(m.workers, id)
			continue
		}
		secret, err := m.Store.GetAgentTokenSecret(ctx, id)
		if err != nil || secret == "" {
			log.Printf("agentdial: agent %d missing token_secret; rotate token after enabling main→agent", id)
			w.cancel()
			delete(m.workers, id)
			continue
		}
		addr := ""
		if a.ControlAddress != nil {
			addr = *a.ControlAddress
		}
		w.updateTarget(addr, secret)
		delete(want, id)
	}

	for id, a := range want {
		secret, err := m.Store.GetAgentTokenSecret(ctx, id)
		if err != nil || secret == "" {
			log.Printf("agentdial: agent %d missing token_secret; rotate token after enabling main→agent", id)
			continue
		}
		addr := ""
		if a.ControlAddress != nil {
			addr = *a.ControlAddress
		}
		wctx, cancel := context.WithCancel(ctx)
		w := &worker{
			mgr:      m,
			agentID:  id,
			cancel:   cancel,
			configCh: make(chan struct{}, 1),
			httpWake: make(chan struct{}, 1),
		}
		w.updateTarget(addr, secret)
		m.workers[id] = w
		go w.run(wctx)
	}
}

type worker struct {
	mgr     *Manager
	agentID int64
	cancel  context.CancelFunc

	mu     sync.Mutex
	base   string
	wsURL  string
	token  string
	ws     *websocket.Conn
	wsLive bool

	configCh chan struct{}
	httpWake chan struct{}
}

func (w *worker) updateTarget(controlAddress, token string) {
	base, wsURL, err := parseControlAddress(controlAddress)
	w.mu.Lock()
	defer w.mu.Unlock()
	w.token = token
	if err != nil {
		log.Printf("agentdial: agent %d bad control_address %q: %v", w.agentID, controlAddress, err)
		w.base = ""
		w.wsURL = ""
		return
	}
	if w.base != base || w.wsURL != wsURL {
		w.base = base
		w.wsURL = wsURL
		if w.ws != nil {
			_ = w.ws.Close(websocket.StatusGoingAway, "retarget")
		}
	}
}

func (w *worker) wakeConfig() {
	select {
	case w.configCh <- struct{}{}:
	default:
	}
	select {
	case w.httpWake <- struct{}{}:
	default:
	}
}

func (w *worker) run(ctx context.Context) {
	go w.httpLoop(ctx)
	w.wsLoop(ctx)
}

func (w *worker) httpLoop(ctx context.Context) {
	heartbeat := time.NewTicker(heartbeatInterval)
	defer heartbeat.Stop()
	poll := time.NewTicker(httpPollInterval)
	defer poll.Stop()

	w.runHTTPOnce(ctx)

	for {
		select {
		case <-ctx.Done():
			return
		case <-heartbeat.C:
			if w.isWSLive() {
				continue
			}
			w.runHTTPOnce(ctx)
		case <-poll.C:
			if w.isWSLive() {
				continue
			}
			w.runHTTPOnce(ctx)
		case <-w.httpWake:
			if w.isWSLive() {
				continue
			}
			w.runHTTPOnce(ctx)
		}
	}
}

func (w *worker) runHTTPOnce(ctx context.Context) {
	if err := w.httpPushConfig(ctx); err != nil {
		log.Printf("agentdial: agent %d http config: %v", w.agentID, err)
	}
	if err := w.httpPullResults(ctx); err != nil {
		log.Printf("agentdial: agent %d http results: %v", w.agentID, err)
	}
}

func (w *worker) wsLoop(ctx context.Context) {
	failures := 0
	for {
		if ctx.Err() != nil {
			return
		}
		connected, err := w.serveWS(ctx)
		w.setWS(nil, false)
		if ctx.Err() != nil {
			return
		}
		if connected {
			failures = 0
		}
		failures++
		if err != nil {
			log.Printf("agentdial: agent %d websocket: %v", w.agentID, err)
		}
		backoff := wsBackoff(failures)
		if failures >= wsFailPreferHTTP {
			log.Printf("agentdial: agent %d websocket unavailable; using HTTP fallback (retry in %s)", w.agentID, backoff)
		}
		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func wsBackoff(failures int) time.Duration {
	if failures < 1 {
		failures = 1
	}
	d := time.Second << min(failures-1, 5)
	if failures >= wsFailPreferHTTP && d < 15*time.Second {
		d = 15 * time.Second
	}
	if d > 30*time.Second {
		d = 30 * time.Second
	}
	return d
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func (w *worker) serveWS(ctx context.Context) (connected bool, err error) {
	w.mu.Lock()
	wsURL := w.wsURL
	token := w.token
	w.mu.Unlock()
	if wsURL == "" || token == "" {
		return false, fmt.Errorf("control target not configured")
	}

	dialCtx, cancel := context.WithTimeout(ctx, wsDialTimeout)
	conn, _, err := websocket.Dial(dialCtx, wsURL, &websocket.DialOptions{
		HTTPHeader: http.Header{"Authorization": []string{"Bearer " + token}},
	})
	cancel()
	if err != nil {
		return false, fmt.Errorf("dial: %w", err)
	}
	defer func() { _ = conn.Close(websocket.StatusNormalClosure, "") }()

	w.setWS(conn, true)
	defer w.setWS(nil, false)
	connected = true

	if err := w.pushSnapshotWS(ctx, conn); err != nil {
		return connected, err
	}

	errCh := make(chan error, 1)
	go func() {
		for {
			_, data, err := conn.Read(ctx)
			if err != nil {
				errCh <- err
				return
			}
			if err := w.handleWSMessage(ctx, conn, data); err != nil {
				log.Printf("agentdial: agent %d ws message: %v", w.agentID, err)
			}
		}
	}()

	ping := time.NewTicker(20 * time.Second)
	defer ping.Stop()

	for {
		select {
		case <-ctx.Done():
			return connected, ctx.Err()
		case err := <-errCh:
			return connected, err
		case <-ping.C:
			if err := w.writeWS(ctx, conn, agentws.Message{Type: agentws.TypePing}); err != nil {
				return connected, err
			}
			pctx, cancel := context.WithTimeout(ctx, writeTimeout)
			err := conn.Ping(pctx)
			cancel()
			if err != nil {
				return connected, err
			}
		case <-w.configCh:
			if err := w.pushSnapshotWS(ctx, conn); err != nil {
				return connected, err
			}
		}
	}
}

func (w *worker) handleWSMessage(ctx context.Context, conn *websocket.Conn, data []byte) error {
	var msg agentws.Message
	if err := json.Unmarshal(data, &msg); err != nil {
		return err
	}
	switch msg.Type {
	case agentws.TypeHello, agentws.TypeHeartbeat:
		return w.mgr.Store.ApplyAgentReport(ctx, w.agentID, msg.Version, msg.Labels, msg.Capabilities, msg.Health)
	case agentws.TypeResult:
		acked, err := ingestResult(ctx, w.mgr.Scheduler, w.agentID, msg)
		if err != nil {
			if errors.Is(err, store.ErrNotAssigned) {
				log.Printf("agentdial: agent %d unassigned check %d; acking drop", w.agentID, msg.CheckID)
				if strings.TrimSpace(msg.ID) != "" {
					return w.writeWS(ctx, conn, agentws.Message{Type: agentws.TypeAck, Acked: []string{msg.ID}})
				}
				return nil
			}
			return err
		}
		if len(acked) > 0 {
			return w.writeWS(ctx, conn, agentws.Message{Type: agentws.TypeAck, Acked: acked})
		}
		return nil
	case agentws.TypeAck, agentws.TypePing:
		return nil
	default:
		return nil
	}
}

func ingestResult(ctx context.Context, eng *scheduler.Engine, agentID int64, msg agentws.Message) ([]string, error) {
	if eng == nil {
		return nil, fmt.Errorf("scheduler not configured")
	}
	if strings.TrimSpace(msg.ID) == "" || msg.CheckID == 0 || msg.OK == nil {
		return nil, fmt.Errorf("invalid result message")
	}
	checkedAt := time.Now().UTC()
	if msg.CheckedAt != nil && !msg.CheckedAt.IsZero() {
		checkedAt = msg.CheckedAt.UTC()
	}
	if err := eng.IngestResult(ctx, store.InsertResultInput{
		ID:        msg.ID,
		CheckID:   msg.CheckID,
		AgentID:   agentID,
		OK:        *msg.OK,
		LatencyMs: msg.LatencyMs,
		Message:   msg.Message,
		CheckedAt: checkedAt,
	}); err != nil {
		return nil, err
	}
	return []string{msg.ID}, nil
}

func (w *worker) pushSnapshotWS(ctx context.Context, conn *websocket.Conn) error {
	snap, err := w.mgr.Store.AgentConfigSnapshot(ctx, w.agentID)
	if err != nil {
		return err
	}
	sp := snap.StatusPage
	msg := agentws.Message{
		Type:          agentws.TypeConfigSnapshot,
		ConfigVersion: snap.ConfigVersion,
		Checks:        snap.Checks,
		StatusPage:    &sp,
		HealthConfig:  snap.HealthConfig,
	}
	return w.writeWS(ctx, conn, msg)
}

func (w *worker) writeWS(ctx context.Context, conn *websocket.Conn, msg agentws.Message) error {
	b, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	wctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	return conn.Write(wctx, websocket.MessageText, b)
}

func (w *worker) setWS(conn *websocket.Conn, live bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.ws = conn
	w.wsLive = live
}

func (w *worker) isWSLive() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.wsLive
}

func (w *worker) httpPushConfig(ctx context.Context) error {
	w.mu.Lock()
	base, token := w.base, w.token
	w.mu.Unlock()
	if base == "" || token == "" {
		return fmt.Errorf("control target not configured")
	}
	snap, err := w.mgr.Store.AgentConfigSnapshot(ctx, w.agentID)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/control/config", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	res, err := w.mgr.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, res.Body)
	if res.StatusCode >= 300 {
		return fmt.Errorf("config push status %d", res.StatusCode)
	}
	// Successful contact counts as liveness even before results pull.
	_ = w.mgr.Store.TouchAgentHeartbeat(ctx, w.agentID, "")
	return nil
}

func (w *worker) httpPullResults(ctx context.Context) error {
	w.mu.Lock()
	base, token := w.base, w.token
	w.mu.Unlock()
	if base == "" || token == "" {
		return fmt.Errorf("control target not configured")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/control/results", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := w.mgr.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, res.Body)
		return fmt.Errorf("results status %d", res.StatusCode)
	}
	var body struct {
		Version      string                    `json:"version"`
		Labels       map[string]string         `json:"labels"`
		Capabilities []string                  `json:"capabilities"`
		Health       *models.AgentHealthSample `json:"health"`
		Results      []struct {
			ID        string     `json:"id"`
			CheckID   int64      `json:"check_id"`
			OK        bool       `json:"ok"`
			LatencyMs int        `json:"latency_ms"`
			Message   string     `json:"message"`
			CheckedAt *time.Time `json:"checked_at"`
		} `json:"results"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		return err
	}
	if err := w.mgr.Store.ApplyAgentReport(ctx, w.agentID, body.Version, body.Labels, body.Capabilities, body.Health); err != nil {
		return err
	}
	if w.mgr.Scheduler == nil {
		return nil
	}
	acked := make([]string, 0, len(body.Results))
	for _, item := range body.Results {
		id := strings.TrimSpace(item.ID)
		if id == "" || item.CheckID == 0 {
			continue
		}
		checkedAt := time.Now().UTC()
		if item.CheckedAt != nil && !item.CheckedAt.IsZero() {
			checkedAt = item.CheckedAt.UTC()
		}
		err := w.mgr.Scheduler.IngestResult(ctx, store.InsertResultInput{
			ID:        id,
			CheckID:   item.CheckID,
			AgentID:   w.agentID,
			OK:        item.OK,
			LatencyMs: item.LatencyMs,
			Message:   item.Message,
			CheckedAt: checkedAt,
		})
		if err != nil {
			if errors.Is(err, store.ErrNotAssigned) {
				acked = append(acked, id)
				continue
			}
			return err
		}
		acked = append(acked, id)
	}
	if len(acked) == 0 {
		return nil
	}
	payload, _ := json.Marshal(map[string]any{"acked": acked})
	ackReq, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/control/ack", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	ackReq.Header.Set("Authorization", "Bearer "+token)
	ackReq.Header.Set("Content-Type", "application/json")
	ackRes, err := w.mgr.HTTP.Do(ackReq)
	if err != nil {
		return err
	}
	defer ackRes.Body.Close()
	_, _ = io.Copy(io.Discard, ackRes.Body)
	if ackRes.StatusCode >= 300 {
		return fmt.Errorf("ack status %d", ackRes.StatusCode)
	}
	return nil
}

// parseControlAddress accepts host:port, http(s)://host:port, or host (defaults http + :8091).
func parseControlAddress(raw string) (baseURL, wsURL string, err error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", "", fmt.Errorf("empty control address")
	}
	if !strings.Contains(raw, "://") {
		// host or host:port
		if !strings.Contains(raw, ":") {
			raw = raw + ":8091"
		}
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "", "", fmt.Errorf("invalid control address %q", raw)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", "", fmt.Errorf("control address must be http or https")
	}
	base := scheme + "://" + u.Host
	wsScheme := "ws"
	if scheme == "https" {
		wsScheme = "wss"
	}
	return base, wsScheme + "://" + u.Host + "/control/ws", nil
}
