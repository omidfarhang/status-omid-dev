package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/omidfarhang/status-omid-dev/agent/store"
	"github.com/omidfarhang/status-omid-dev/internal/agentws"
	"github.com/omidfarhang/status-omid-dev/internal/models"
)

const (
	heartbeatInterval = 15 * time.Second
	httpPollInterval  = 30 * time.Second
	resultBatchSize   = 50
	wsFailPreferHTTP  = 3
	wsDialTimeout     = 15 * time.Second
	writeTimeout      = 10 * time.Second
	pruneInterval     = time.Hour
)

// DefaultCapabilities lists probe types this agent binary can run.
var DefaultCapabilities = []string{
	"http", "tcp", "icmp", "dns", "ssl", "agent_reachability", "http_chain",
}

// Client talks to main over WebSocket (preferred) with HTTP poll/push fallback.
type Client struct {
	BaseURL string
	Token   string
	Version string
	Store   *store.Store
	HTTP    *http.Client
	// Retention controls how long acked local results are kept (default/min 24h).
	Retention time.Duration
	// Labels are optional agent-reported labels (STATUS_LABELS JSON), sent on hello/heartbeat.
	Labels map[string]string
	// Capabilities defaults to DefaultCapabilities when empty.
	Capabilities []string
	Health       func() *models.AgentHealthSample

	// OnConfig is invoked after a config snapshot is applied locally.
	OnConfig func()
	// OnStatusPage is invoked after status page settings are applied from a snapshot.
	OnStatusPage   func(models.AgentStatusPageConfig)
	OnHealthConfig func(*models.AgentHealthConfig)

	mu               sync.Mutex
	ws               *websocket.Conn
	wsLive           bool
	wsWake           chan struct{}
	httpWake         chan struct{}
	baseURL          string
	wsURL            string
	httpConfigLoaded bool
}

// New builds a client. baseURL is STATUS_URL (http/https).
func New(baseURL, token, version string, st *store.Store) (*Client, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return nil, fmt.Errorf("STATUS_URL is required")
	}
	if strings.TrimSpace(token) == "" {
		return nil, fmt.Errorf("STATUS_TOKEN is required")
	}
	u, err := url.Parse(base)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("invalid STATUS_URL %q", baseURL)
	}
	wsScheme := "wss"
	if u.Scheme == "http" {
		wsScheme = "ws"
	} else if u.Scheme != "https" {
		return nil, fmt.Errorf("STATUS_URL must be http or https")
	}
	wsURL := wsScheme + "://" + u.Host + strings.TrimSuffix(u.Path, "/") + "/agent/ws"

	if version == "" {
		version = "dev"
	}
	return &Client{
		BaseURL:   base,
		Token:     token,
		Version:   version,
		Store:     st,
		HTTP:      &http.Client{Timeout: 30 * time.Second},
		Retention: store.DefaultRetention,
		wsWake:    make(chan struct{}, 1),
		httpWake:  make(chan struct{}, 1),
		baseURL:   base,
		wsURL:     wsURL,
	}, nil
}

func (c *Client) retention() time.Duration {
	if c.Retention <= 0 {
		return store.DefaultRetention
	}
	if c.Retention < store.MinRetention {
		return store.MinRetention
	}
	return c.Retention
}

// NotifyPending wakes flush loops after a new local result is written.
func (c *Client) NotifyPending() {
	if c.isWSLive() {
		select {
		case c.wsWake <- struct{}{}:
		default:
		}
		return
	}
	select {
	case c.httpWake <- struct{}{}:
	default:
	}
}

// Start runs WS + HTTP fallback until ctx is cancelled.
func (c *Client) Start(ctx context.Context) {
	go c.pruneLoop(ctx)
	go c.httpFallbackLoop(ctx)
	c.wsLoop(ctx)
}

func (c *Client) pruneLoop(ctx context.Context) {
	ticker := time.NewTicker(pruneInterval)
	defer ticker.Stop()
	c.runPrune(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.runPrune(ctx)
		}
	}
}

func (c *Client) runPrune(ctx context.Context) {
	ret := c.retention()
	if n, err := c.Store.PruneAcked(ctx, ret); err != nil {
		log.Printf("agent: prune acked: %v", err)
	} else if n > 0 {
		log.Printf("agent: pruned %d acked results", n)
	}
	if n, err := c.Store.PruneStalePending(ctx, ret); err != nil {
		log.Printf("agent: prune pending: %v", err)
	} else if n > 0 {
		log.Printf("agent: pruned %d stale unacked results", n)
	}
}

func (c *Client) capabilities() []string {
	if len(c.Capabilities) > 0 {
		return c.Capabilities
	}
	return DefaultCapabilities
}

func (c *Client) helloMessage(typ string) agentws.Message {
	msg := agentws.Message{
		Type:         typ,
		Version:      c.Version,
		Capabilities: c.capabilities(),
	}
	if c.Health != nil {
		msg.Health = c.Health()
	}
	if len(c.Labels) > 0 {
		msg.Labels = c.Labels
	}
	return msg
}

func (c *Client) httpFallbackLoop(ctx context.Context) {
	heartbeat := time.NewTicker(heartbeatInterval)
	defer heartbeat.Stop()
	poll := time.NewTicker(httpPollInterval)
	defer poll.Stop()

	// Initial HTTP sync in case WS is slow/unavailable.
	c.runHTTPOnce(ctx)

	for {
		select {
		case <-ctx.Done():
			return
		case <-heartbeat.C:
			if c.isWSLive() {
				continue
			}
			if err := c.httpHeartbeat(ctx); err != nil {
				log.Printf("agent: http heartbeat: %v", err)
			}
			if err := c.httpFlushResults(ctx); err != nil {
				log.Printf("agent: http flush: %v", err)
			}
		case <-poll.C:
			if c.isWSLive() {
				continue
			}
			if err := c.httpPollConfig(ctx); err != nil {
				log.Printf("agent: http config: %v", err)
			}
		case <-c.httpWake:
			if c.isWSLive() {
				continue
			}
			if err := c.httpFlushResults(ctx); err != nil {
				log.Printf("agent: http flush: %v", err)
			}
		}
	}
}

func (c *Client) runHTTPOnce(ctx context.Context) {
	if c.isWSLive() {
		return
	}
	if err := c.httpHeartbeat(ctx); err != nil {
		log.Printf("agent: http heartbeat: %v", err)
	}
	if err := c.httpPollConfig(ctx); err != nil {
		log.Printf("agent: http config: %v", err)
	}
	if err := c.httpFlushResults(ctx); err != nil {
		log.Printf("agent: http flush: %v", err)
	}
}

func (c *Client) wsLoop(ctx context.Context) {
	failures := 0
	for {
		if ctx.Err() != nil {
			return
		}
		connected, err := c.serveWS(ctx)
		if ctx.Err() != nil {
			return
		}
		c.setWS(nil, false)
		if connected {
			failures = 0
		}
		failures++
		if err != nil {
			log.Printf("agent: websocket: %v", err)
		}
		backoff := wsBackoff(failures)
		if failures >= wsFailPreferHTTP {
			// Prefer HTTP for a while; still retry WS on the longer cadence.
			log.Printf("agent: websocket unavailable; using HTTP fallback (retry in %s)", backoff)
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
	d := time.Second << min(failures-1, 5) // 1s .. 32s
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

func (c *Client) serveWS(ctx context.Context) (connected bool, err error) {
	dialCtx, cancel := context.WithTimeout(ctx, wsDialTimeout)
	conn, _, err := websocket.Dial(dialCtx, c.wsURL, &websocket.DialOptions{
		HTTPHeader: http.Header{
			"Authorization": []string{"Bearer " + c.Token},
		},
	})
	cancel()
	if err != nil {
		return false, fmt.Errorf("dial: %w", err)
	}
	defer func() {
		_ = conn.Close(websocket.StatusNormalClosure, "")
	}()

	c.setWS(conn, true)
	defer c.setWS(nil, false)
	connected = true

	if err := c.writeWS(ctx, c.helloMessage(agentws.TypeHello)); err != nil {
		return connected, fmt.Errorf("hello: %w", err)
	}

	errCh := make(chan error, 1)
	go func() {
		for {
			_, data, err := conn.Read(ctx)
			if err != nil {
				errCh <- err
				return
			}
			if err := c.handleWSMessage(ctx, data); err != nil {
				log.Printf("agent: ws message: %v", err)
			}
		}
	}()

	ticker := time.NewTicker(heartbeatInterval)
	defer ticker.Stop()

	if err := c.flushWS(ctx); err != nil {
		log.Printf("agent: ws flush: %v", err)
	}

	for {
		select {
		case <-ctx.Done():
			return connected, ctx.Err()
		case err := <-errCh:
			return connected, err
		case <-ticker.C:
			if err := c.writeWS(ctx, c.helloMessage(agentws.TypeHeartbeat)); err != nil {
				return connected, err
			}
			if err := c.flushWS(ctx); err != nil {
				log.Printf("agent: ws flush: %v", err)
			}
		case <-c.wsWake:
			if err := c.flushWS(ctx); err != nil {
				log.Printf("agent: ws flush: %v", err)
			}
		}
	}
}

func (c *Client) handleWSMessage(ctx context.Context, data []byte) error {
	var msg agentws.Message
	if err := json.Unmarshal(data, &msg); err != nil {
		return err
	}
	switch msg.Type {
	case agentws.TypeConfigSnapshot:
		checks := msg.Checks
		if checks == nil {
			checks = []models.Check{}
		}
		sp := models.DefaultAgentStatusPageConfig()
		if msg.StatusPage != nil {
			sp = *msg.StatusPage
		}
		if err := c.Store.ApplySnapshot(ctx, msg.ConfigVersion, checks, sp, msg.HealthConfig); err != nil {
			return err
		}
		if c.OnHealthConfig != nil {
			c.OnHealthConfig(msg.HealthConfig)
		}
		if c.OnStatusPage != nil {
			c.OnStatusPage(sp)
		}
		if c.OnConfig != nil {
			c.OnConfig()
		}
	case agentws.TypeConfigUpdated, agentws.TypePing:
		// Snapshot follows config_updated; ping is keepalive.
	case agentws.TypeAck:
		if err := c.Store.MarkAcked(ctx, msg.Acked); err != nil {
			return err
		}
	default:
		// Ignore unknown / agent-originated echoes.
	}
	return nil
}

func (c *Client) flushWS(ctx context.Context) error {
	for {
		pending, err := c.Store.ListPending(ctx, resultBatchSize)
		if err != nil {
			return err
		}
		if len(pending) == 0 {
			return nil
		}
		for _, r := range pending {
			ok := r.OK
			checked := r.CheckedAt
			msg := agentws.Message{
				Type:      agentws.TypeResult,
				ID:        r.ID,
				CheckID:   r.CheckID,
				OK:        &ok,
				LatencyMs: r.LatencyMs,
				Message:   r.Message,
				CheckedAt: &checked,
			}
			if err := c.writeWS(ctx, msg); err != nil {
				return err
			}
		}
		// Wait briefly for acks; if connection dies, pending remains for HTTP/WS replay.
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
		// If still pending same batch, stop to avoid tight loop without acks.
		still, err := c.Store.ListPending(ctx, 1)
		if err != nil {
			return err
		}
		if len(still) > 0 && still[0].ID == pending[0].ID {
			return nil
		}
	}
}

func (c *Client) writeWS(ctx context.Context, msg agentws.Message) error {
	c.mu.Lock()
	conn := c.ws
	c.mu.Unlock()
	if conn == nil {
		return fmt.Errorf("websocket not connected")
	}
	b, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	wctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ws != conn {
		return fmt.Errorf("websocket replaced")
	}
	return conn.Write(wctx, websocket.MessageText, b)
}

func (c *Client) setWS(conn *websocket.Conn, live bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ws = conn
	c.wsLive = live
}

func (c *Client) isWSLive() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.wsLive
}

type configResponse struct {
	Unchanged     bool                         `json:"unchanged"`
	ConfigVersion int64                        `json:"config_version"`
	Checks        []models.Check               `json:"checks"`
	StatusPage    models.AgentStatusPageConfig `json:"status_page"`
	HealthConfig  *models.AgentHealthConfig    `json:"health_config"`
}

func (c *Client) httpPollConfig(ctx context.Context) error {
	since, err := c.Store.ConfigVersion(ctx)
	if err != nil {
		return err
	}
	u := c.baseURL + "/agent/config"
	if c.httpConfigLoaded && since > 0 {
		u += "?since=" + fmt.Sprintf("%d", since)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	c.auth(req)
	res, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("config: status %d: %s", res.StatusCode, truncate(body))
	}
	var snap configResponse
	if err := json.Unmarshal(body, &snap); err != nil {
		return err
	}
	if snap.Unchanged {
		return nil
	}
	checks := snap.Checks
	if checks == nil {
		checks = []models.Check{}
	}
	sp := snap.StatusPage
	if sp.CheckIDs == nil {
		sp.CheckIDs = []int64{}
	}
	if err := c.Store.ApplySnapshot(ctx, snap.ConfigVersion, checks, sp, snap.HealthConfig); err != nil {
		return err
	}
	c.httpConfigLoaded = true
	if c.OnHealthConfig != nil {
		c.OnHealthConfig(snap.HealthConfig)
	}
	if c.OnStatusPage != nil {
		c.OnStatusPage(sp)
	}
	if c.OnConfig != nil {
		c.OnConfig()
	}
	return nil
}

func (c *Client) httpHeartbeat(ctx context.Context) error {
	hello := c.helloMessage(agentws.TypeHeartbeat)
	body := map[string]any{"version": hello.Version, "capabilities": hello.Capabilities}
	if len(hello.Labels) > 0 {
		body["labels"] = hello.Labels
	}
	if hello.Health != nil {
		body["health"] = hello.Health
	}
	payload, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/agent/heartbeat", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	c.auth(req)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(res.Body)
		return fmt.Errorf("heartbeat: status %d: %s", res.StatusCode, truncate(b))
	}
	return nil
}

type resultsRequest struct {
	Results []resultItem `json:"results"`
}

type resultItem struct {
	ID        string    `json:"id"`
	CheckID   int64     `json:"check_id"`
	OK        bool      `json:"ok"`
	LatencyMs int       `json:"latency_ms"`
	Message   string    `json:"message"`
	CheckedAt time.Time `json:"checked_at"`
}

type resultsResponse struct {
	Acked []string `json:"acked"`
}

func (c *Client) httpFlushResults(ctx context.Context) error {
	for {
		pending, err := c.Store.ListPending(ctx, resultBatchSize)
		if err != nil {
			return err
		}
		if len(pending) == 0 {
			return nil
		}
		reqBody := resultsRequest{Results: make([]resultItem, 0, len(pending))}
		for _, r := range pending {
			reqBody.Results = append(reqBody.Results, resultItem{
				ID:        r.ID,
				CheckID:   r.CheckID,
				OK:        r.OK,
				LatencyMs: r.LatencyMs,
				Message:   r.Message,
				CheckedAt: r.CheckedAt.UTC(),
			})
		}
		payload, err := json.Marshal(reqBody)
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/agent/results", bytes.NewReader(payload))
		if err != nil {
			return err
		}
		c.auth(req)
		req.Header.Set("Content-Type", "application/json")
		res, err := c.HTTP.Do(req)
		if err != nil {
			return err
		}
		body, err := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if err != nil {
			return err
		}
		if res.StatusCode != http.StatusOK {
			return fmt.Errorf("results: status %d: %s", res.StatusCode, truncate(body))
		}
		var ack resultsResponse
		if err := json.Unmarshal(body, &ack); err != nil {
			return err
		}
		if err := c.Store.MarkAcked(ctx, ack.Acked); err != nil {
			return err
		}
		if len(ack.Acked) == 0 {
			return nil
		}
	}
}

func (c *Client) auth(req *http.Request) {
	req.Header.Set("Authorization", "Bearer "+c.Token)
}

func truncate(b []byte) string {
	const max = 200
	s := strings.TrimSpace(string(b))
	if len(s) > max {
		return s[:max] + "…"
	}
	return s
}
