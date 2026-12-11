package agentws

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/omidfarhang/status-omid-dev/internal/auth"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/scheduler"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

// Handler upgrades /agent/ws and runs the agent message loop.
type Handler struct {
	Hub       *Hub
	Store     *store.Store
	Scheduler *scheduler.Engine
}

// ServeHTTP authenticates with Bearer token, upgrades, and serves the session.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	agent, err := resolveBearerAgent(r.Context(), h.Store, r.Header.Get("Authorization"))
	if err != nil {
		http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
		return
	}

	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		// Agents are non-browser clients; Origin may be empty or arbitrary.
		InsecureSkipVerify: true,
	})
	if err != nil {
		return
	}
	conn := &Conn{AgentID: agent.ID, WS: ws}
	h.Hub.Register(conn)
	ctx, cancel := context.WithCancel(context.Background())
	defer func() {
		cancel()
		h.Hub.Unregister(conn)
		_ = ws.Close(websocket.StatusNormalClosure, "")
	}()

	go h.pingLoop(ctx, conn)

	for {
		_, data, err := ws.Read(ctx)
		if err != nil {
			return
		}
		var msg Message
		if err := json.Unmarshal(data, &msg); err != nil {
			log.Printf("agentws: bad message from agent %d: %v", agent.ID, err)
			continue
		}
		if err := h.handleMessage(ctx, conn, agent, msg); err != nil {
			log.Printf("agentws: handle %s agent=%d: %v", msg.Type, agent.ID, err)
			return
		}
	}
}

func (h *Handler) pingLoop(ctx context.Context, c *Conn) {
	ticker := time.NewTicker(pingInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := c.write(ctx, Message{Type: TypePing}); err != nil {
				return
			}
			pctx, cancel := context.WithTimeout(ctx, writeTimeout)
			err := c.WS.Ping(pctx)
			cancel()
			if err != nil {
				return
			}
		}
	}
}

func (h *Handler) handleMessage(ctx context.Context, c *Conn, agent *models.Agent, msg Message) error {
	switch msg.Type {
	case TypeHello:
		if err := h.Store.ApplyAgentReport(ctx, agent.ID, msg.Version, msg.Labels, msg.Capabilities, msg.Health); err != nil {
			return err
		}
		return c.sendSnapshot(ctx, true)

	case TypeHeartbeat:
		return h.Store.ApplyAgentReport(ctx, agent.ID, msg.Version, msg.Labels, msg.Capabilities, msg.Health)

	case TypeResult:
		acked, err := ingestOneResult(ctx, h.Scheduler, agent.ID, msg)
		if err != nil {
			// Soft-reject unassigned results: ack so the agent stops replaying, keep the socket open.
			if errors.Is(err, store.ErrNotAssigned) {
				log.Printf("agentws: agent %d reported unassigned check %d; dropping", agent.ID, msg.CheckID)
				if strings.TrimSpace(msg.ID) != "" {
					return c.write(ctx, Message{Type: TypeAck, Acked: []string{msg.ID}})
				}
				return nil
			}
			return err
		}
		if len(acked) > 0 {
			return c.write(ctx, Message{Type: TypeAck, Acked: acked})
		}
		return nil

	case TypeAck:
		// Optional agent ack of applied config version — ignore.
		return nil

	case TypePing:
		return nil

	default:
		log.Printf("agentws: unknown type %q from agent %d", msg.Type, agent.ID)
		return nil
	}
}

func ingestOneResult(ctx context.Context, eng *scheduler.Engine, agentID int64, msg Message) ([]string, error) {
	if eng == nil {
		return nil, errors.New("scheduler not configured")
	}
	if strings.TrimSpace(msg.ID) == "" || msg.CheckID == 0 || msg.OK == nil {
		return nil, errors.New("invalid result message")
	}
	checkedAt := time.Now().UTC()
	if msg.CheckedAt != nil && !msg.CheckedAt.IsZero() {
		checkedAt = msg.CheckedAt.UTC()
	}
	err := eng.IngestResult(ctx, store.InsertResultInput{
		ID:        msg.ID,
		CheckID:   msg.CheckID,
		AgentID:   agentID,
		OK:        *msg.OK,
		LatencyMs: msg.LatencyMs,
		Message:   msg.Message,
		CheckedAt: checkedAt,
	})
	if err != nil {
		return nil, err
	}
	return []string{msg.ID}, nil
}

// resolveBearerAgent looks up an agent by Authorization: Bearer <token>.
func resolveBearerAgent(ctx context.Context, st *store.Store, header string) (*models.Agent, error) {
	const prefix = "Bearer "
	if st == nil || !strings.HasPrefix(header, prefix) {
		return nil, auth.ErrUnauthorized
	}
	token := strings.TrimSpace(strings.TrimPrefix(header, prefix))
	if token == "" {
		return nil, auth.ErrUnauthorized
	}
	a, err := st.GetAgentByTokenHash(ctx, auth.HashToken(token))
	if errors.Is(err, store.ErrNotFound) {
		return nil, auth.ErrUnauthorized
	}
	return a, err
}
