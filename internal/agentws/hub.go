package agentws

import (
	"context"
	"encoding/json"
	"log"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/omidfarhang/status-omid-dev/internal/scheduler"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

const (
	pingInterval = 20 * time.Second
	writeTimeout = 10 * time.Second
)

// Hub tracks live agent WebSocket connections and pushes config snapshots.
type Hub struct {
	Store     *store.Store
	Scheduler *scheduler.Engine

	mu    sync.Mutex
	conns map[int64]*Conn
}

// Conn is one authenticated agent WebSocket session.
type Conn struct {
	AgentID int64
	WS      *websocket.Conn

	mu      sync.Mutex
	lastVer int64
	hub     *Hub
}

// New creates a hub and registers for scheduler config-change notifications.
func New(st *store.Store, eng *scheduler.Engine) *Hub {
	h := &Hub{
		Store:     st,
		Scheduler: eng,
		conns:     make(map[int64]*Conn),
	}
	if eng != nil {
		eng.OnChange(h.NotifyConfigChange)
	}
	return h
}

// Register adds a connection, closing any previous socket for the same agent.
func (h *Hub) Register(c *Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if old, ok := h.conns[c.AgentID]; ok && old != c {
		_ = old.WS.Close(websocket.StatusGoingAway, "replaced")
	}
	c.hub = h
	h.conns[c.AgentID] = c
}

// Unregister removes a connection if it is still the active one.
func (h *Hub) Unregister(c *Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if cur, ok := h.conns[c.AgentID]; ok && cur == c {
		delete(h.conns, c.AgentID)
	}
}

// NotifyConfigChange pushes updated snapshots to connected agents (async).
func (h *Hub) NotifyConfigChange() {
	go h.pushAllChanged(context.Background())
}

// PushConfig sends a full config_snapshot to one connected agent if present.
func (h *Hub) PushConfig(ctx context.Context, agentID int64) error {
	h.mu.Lock()
	c := h.conns[agentID]
	h.mu.Unlock()
	if c == nil {
		return nil
	}
	return c.sendSnapshot(ctx, true)
}

func (h *Hub) pushAllChanged(ctx context.Context) {
	h.mu.Lock()
	list := make([]*Conn, 0, len(h.conns))
	for _, c := range h.conns {
		list = append(list, c)
	}
	h.mu.Unlock()

	for _, c := range list {
		if err := c.sendSnapshot(ctx, false); err != nil {
			log.Printf("agentws: push config agent=%d: %v", c.AgentID, err)
		}
	}
}

func (c *Conn) sendSnapshot(ctx context.Context, force bool) error {
	if c.hub == nil || c.hub.Store == nil {
		return nil
	}
	snap, err := c.hub.Store.AgentConfigSnapshot(ctx, c.AgentID)
	if err != nil {
		return err
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if !force && snap.ConfigVersion == c.lastVer {
		return nil
	}

	// Hint then full snapshot (agent may treat either).
	if err := c.writeLocked(ctx, Message{Type: TypeConfigUpdated, ConfigVersion: snap.ConfigVersion}); err != nil {
		return err
	}
	sp := snap.StatusPage
	msg := Message{
		Type:          TypeConfigSnapshot,
		ConfigVersion: snap.ConfigVersion,
		Checks:        snap.Checks,
		StatusPage:    &sp,
		HealthConfig:  snap.HealthConfig,
	}
	if err := c.writeLocked(ctx, msg); err != nil {
		return err
	}
	c.lastVer = snap.ConfigVersion
	return nil
}

func (c *Conn) write(ctx context.Context, msg Message) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.writeLocked(ctx, msg)
}

func (c *Conn) writeLocked(ctx context.Context, msg Message) error {
	wctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	b, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	return c.WS.Write(wctx, websocket.MessageText, b)
}
