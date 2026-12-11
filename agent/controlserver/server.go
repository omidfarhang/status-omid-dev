// Package controlserver accepts inbound control connections from main (main→agent).
package controlserver

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/omidfarhang/status-omid-dev/agent/client"
	"github.com/omidfarhang/status-omid-dev/agent/store"
	"github.com/omidfarhang/status-omid-dev/internal/agentws"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	mainstore "github.com/omidfarhang/status-omid-dev/internal/store"
)

const (
	writeTimeout      = 10 * time.Second
	resultBatchSize   = 50
	heartbeatInterval = 15 * time.Second
	pruneInterval     = time.Hour
	maxJSONBodyBytes  = 1 << 20 // 1 MiB; matches main API JSON body cap
)

// Server listens for main's control WS/HTTP using the enrollment token as bearer auth.
type Server struct {
	ListenAddr   string
	Token        string
	Version      string
	Store        *store.Store
	Retention    time.Duration
	Labels       map[string]string
	Capabilities []string
	Health       func() *models.AgentHealthSample

	OnConfig       func()
	OnStatusPage   func(models.AgentStatusPageConfig)
	OnHealthConfig func(*models.AgentHealthConfig)

	// RateLimit and RateWindow override the default per-IP control HTTP limits when > 0.
	RateLimit  int
	RateWindow time.Duration

	mu       sync.Mutex
	ws       *websocket.Conn
	wsLive   bool
	wsWake   chan struct{}
	httpSrv  *http.Server
	listener net.Listener
}

// DefaultListenAddr is the recommended STATUS_CONTROL_LISTEN bind (loopback).
// Prefer a TLS reverse proxy in front and set control_address to https://....
// Use 0.0.0.0 only when intentionally exposing the control port (e.g. Docker
// publish); restrict with host bind / firewall.
const DefaultListenAddr = "127.0.0.1:8091"

// New builds an inbound control server. listenAddr is host:port (prefer 127.0.0.1:8091).
func New(listenAddr, token, version string, st *store.Store) (*Server, error) {
	addr := strings.TrimSpace(listenAddr)
	if addr == "" {
		return nil, fmt.Errorf("STATUS_CONTROL_LISTEN is required")
	}
	if strings.TrimSpace(token) == "" {
		return nil, fmt.Errorf("STATUS_TOKEN is required")
	}
	if version == "" {
		version = "dev"
	}
	return &Server{
		ListenAddr: addr,
		Token:      token,
		Version:    version,
		Store:      st,
		Retention:  store.DefaultRetention,
		wsWake:     make(chan struct{}, 1),
	}, nil
}

func (s *Server) retention() time.Duration {
	if s.Retention <= 0 {
		return store.DefaultRetention
	}
	if s.Retention < store.MinRetention {
		return store.MinRetention
	}
	return s.Retention
}

func (s *Server) capabilities() []string {
	if len(s.Capabilities) > 0 {
		return s.Capabilities
	}
	return client.DefaultCapabilities
}

// NotifyPending wakes the live WS session to flush results.
func (s *Server) NotifyPending() {
	s.mu.Lock()
	live := s.wsLive
	s.mu.Unlock()
	if !live {
		return
	}
	select {
	case s.wsWake <- struct{}{}:
	default:
	}
}

// Start serves control HTTP/WS until ctx is cancelled.
func (s *Server) Start(ctx context.Context) {
	mux := http.NewServeMux()
	mux.HandleFunc("/control/ws", s.handleWS)
	mux.HandleFunc("/control/config", s.requireAuth(s.handleConfig))
	mux.HandleFunc("/control/results", s.requireAuth(s.handleResults))
	mux.HandleFunc("/control/ack", s.requireAuth(s.handleAck))
	mux.HandleFunc("/control/hello", s.requireAuth(s.handleHello))

	limit := s.RateLimit
	if limit <= 0 {
		limit = defaultRateLimit
	}
	window := s.RateWindow
	if window <= 0 {
		window = defaultRateWindow
	}
	handler := rateLimit(limit, window, mux)

	ln, err := net.Listen("tcp", s.ListenAddr)
	if err != nil {
		log.Printf("agent control: listen %s: %v", s.ListenAddr, err)
		return
	}
	s.mu.Lock()
	s.listener = ln
	s.httpSrv = &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}
	srv := s.httpSrv
	s.mu.Unlock()

	go s.pruneLoop(ctx)

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	log.Printf("agent control: listening on %s (main→agent)", ln.Addr().String())
	if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		log.Printf("agent control: serve: %v", err)
	}
}

// Addr returns the bound listen address when running.
func (s *Server) Addr() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listener == nil {
		return ""
	}
	return s.listener.Addr().String()
}

func (s *Server) pruneLoop(ctx context.Context) {
	ticker := time.NewTicker(pruneInterval)
	defer ticker.Stop()
	s.runPrune(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.runPrune(ctx)
		}
	}
}

func (s *Server) runPrune(ctx context.Context) {
	ret := s.retention()
	if n, err := s.Store.PruneAcked(ctx, ret); err != nil {
		log.Printf("agent control: prune acked: %v", err)
	} else if n > 0 {
		log.Printf("agent control: pruned %d acked results", n)
	}
	if n, err := s.Store.PruneStalePending(ctx, ret); err != nil {
		log.Printf("agent control: prune pending: %v", err)
	} else if n > 0 {
		log.Printf("agent control: pruned %d stale unacked results", n)
	}
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.authorized(r.Header.Get("Authorization")) {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func (s *Server) authorized(header string) bool {
	const prefix = "Bearer "
	if !strings.HasPrefix(header, prefix) {
		return false
	}
	token := strings.TrimSpace(strings.TrimPrefix(header, prefix))
	if token == "" {
		return false
	}
	want := []byte(s.Token)
	got := []byte(token)
	if len(want) != len(got) {
		return false
	}
	return subtle.ConstantTimeCompare(want, got) == 1
}

func (s *Server) handleHello(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, http.StatusOK, s.helloPayload())
}

func (s *Server) helloPayload() map[string]any {
	out := map[string]any{
		"version":      s.Version,
		"capabilities": s.capabilities(),
	}
	if len(s.Labels) > 0 {
		out["labels"] = s.Labels
	}
	if s.Health != nil {
		if sample := s.Health(); sample != nil {
			out["health"] = sample
		}
	}
	return out
}

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	var snap mainstore.AgentConfigSnapshot
	defer r.Body.Close()
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&snap); err != nil {
		http.Error(w, `{"error":"invalid json"}`, http.StatusBadRequest)
		return
	}
	if err := s.applySnapshot(r.Context(), snap.ConfigVersion, snap.Checks, snap.StatusPage, snap.HealthConfig); err != nil {
		http.Error(w, `{"error":"apply failed"}`, http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "config_version": snap.ConfigVersion})
}

func (s *Server) handleResults(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	pending, err := s.Store.ListPending(r.Context(), resultBatchSize)
	if err != nil {
		http.Error(w, `{"error":"list failed"}`, http.StatusInternalServerError)
		return
	}
	type item struct {
		ID        string    `json:"id"`
		CheckID   int64     `json:"check_id"`
		OK        bool      `json:"ok"`
		LatencyMs int       `json:"latency_ms"`
		Message   string    `json:"message"`
		CheckedAt time.Time `json:"checked_at"`
	}
	results := make([]item, 0, len(pending))
	for _, p := range pending {
		results = append(results, item{
			ID:        p.ID,
			CheckID:   p.CheckID,
			OK:        p.OK,
			LatencyMs: p.LatencyMs,
			Message:   p.Message,
			CheckedAt: p.CheckedAt,
		})
	}
	payload := s.helloPayload()
	payload["results"] = results
	writeJSON(w, http.StatusOK, payload)
}

func (s *Server) handleAck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Acked []string `json:"acked"`
	}
	defer r.Body.Close()
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil && err != io.EOF {
		http.Error(w, `{"error":"invalid json"}`, http.StatusBadRequest)
		return
	}
	if err := s.Store.MarkAcked(r.Context(), body.Acked); err != nil {
		http.Error(w, `{"error":"ack failed"}`, http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	if !s.authorized(r.Header.Get("Authorization")) {
		http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
		return
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	ctx := r.Context()
	s.setWS(conn, true)
	defer func() {
		s.setWS(nil, false)
		_ = conn.Close(websocket.StatusNormalClosure, "")
	}()

	// Announce identity so main can mark online.
	if err := s.writeWS(ctx, conn, s.wsHello(agentws.TypeHello)); err != nil {
		return
	}

	errCh := make(chan error, 1)
	go func() {
		for {
			_, data, err := conn.Read(ctx)
			if err != nil {
				errCh <- err
				return
			}
			if err := s.handleWSMessage(ctx, data); err != nil {
				log.Printf("agent control: ws message: %v", err)
			}
		}
	}()

	ticker := time.NewTicker(heartbeatInterval)
	defer ticker.Stop()
	_ = s.flushWS(ctx, conn)

	for {
		select {
		case <-ctx.Done():
			return
		case <-errCh:
			return
		case <-ticker.C:
			if err := s.writeWS(ctx, conn, s.wsHello(agentws.TypeHeartbeat)); err != nil {
				return
			}
			if err := s.flushWS(ctx, conn); err != nil {
				log.Printf("agent control: ws flush: %v", err)
			}
		case <-s.wsWake:
			if err := s.flushWS(ctx, conn); err != nil {
				log.Printf("agent control: ws flush: %v", err)
			}
		}
	}
}

func (s *Server) wsHello(typ string) agentws.Message {
	msg := agentws.Message{
		Type:         typ,
		Version:      s.Version,
		Capabilities: s.capabilities(),
	}
	if s.Health != nil {
		msg.Health = s.Health()
	}
	if len(s.Labels) > 0 {
		msg.Labels = s.Labels
	}
	return msg
}

func (s *Server) handleWSMessage(ctx context.Context, data []byte) error {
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
		return s.applySnapshot(ctx, msg.ConfigVersion, checks, sp, msg.HealthConfig)
	case agentws.TypeConfigUpdated, agentws.TypePing:
		return nil
	case agentws.TypeAck:
		return s.Store.MarkAcked(ctx, msg.Acked)
	default:
		return nil
	}
}

func (s *Server) applySnapshot(ctx context.Context, version int64, checks []models.Check, sp models.AgentStatusPageConfig, healthConfig *models.AgentHealthConfig) error {
	if checks == nil {
		checks = []models.Check{}
	}
	if err := s.Store.ApplySnapshot(ctx, version, checks, sp, healthConfig); err != nil {
		return err
	}
	if s.OnHealthConfig != nil {
		s.OnHealthConfig(healthConfig)
	}
	if s.OnStatusPage != nil {
		s.OnStatusPage(sp)
	}
	if s.OnConfig != nil {
		s.OnConfig()
	}
	return nil
}

func (s *Server) flushWS(ctx context.Context, conn *websocket.Conn) error {
	for {
		pending, err := s.Store.ListPending(ctx, resultBatchSize)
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
			if err := s.writeWS(ctx, conn, msg); err != nil {
				return err
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
		still, err := s.Store.ListPending(ctx, 1)
		if err != nil {
			return err
		}
		if len(still) > 0 && still[0].ID == pending[0].ID {
			return nil
		}
	}
}

func (s *Server) writeWS(ctx context.Context, conn *websocket.Conn, msg agentws.Message) error {
	b, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	wctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	return conn.Write(wctx, websocket.MessageText, b)
}

func (s *Server) setWS(conn *websocket.Conn, live bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ws != nil && s.ws != conn {
		_ = s.ws.Close(websocket.StatusGoingAway, "replaced")
	}
	s.ws = conn
	s.wsLive = live
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
