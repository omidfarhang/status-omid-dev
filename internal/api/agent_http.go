package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/auth"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

const agentCtxKey ctxKey = 2

// AgentFromContext returns the authenticated remote agent, if any.
func AgentFromContext(ctx context.Context) (*models.Agent, bool) {
	a, ok := ctx.Value(agentCtxKey).(*models.Agent)
	return a, ok
}

func withAgent(ctx context.Context, a *models.Agent) context.Context {
	return context.WithValue(ctx, agentCtxKey, a)
}

// RequireAgentAuth authenticates /agent/* requests via Bearer enrollment token.
func (s *Server) RequireAgentAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a, err := resolveAgentBearer(r.Context(), s.Store, r.Header.Get("Authorization"))
		if err != nil {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next.ServeHTTP(w, r.WithContext(withAgent(r.Context(), a)))
	})
}

func resolveAgentBearer(ctx context.Context, st *store.Store, header string) (*models.Agent, error) {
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

// HandleAgentConfig returns a full config snapshot, or a short-circuit when unchanged.
// GET /agent/config?since=<config_version>
func (s *Server) HandleAgentConfig(w http.ResponseWriter, r *http.Request) {
	agent, ok := AgentFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var since int64
	if v := r.URL.Query().Get("since"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid since")
			return
		}
		since = n
	}

	snap, err := s.Store.AgentConfigSnapshot(r.Context(), agent.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load config")
		return
	}

	if since > 0 && snap.ConfigVersion == since {
		writeJSON(w, http.StatusOK, map[string]any{
			"unchanged":      true,
			"config_version": snap.ConfigVersion,
		})
		return
	}

	writeJSON(w, http.StatusOK, snap)
}

type agentHeartbeatRequest struct {
	Version      string            `json:"version"`
	Labels       map[string]string `json:"labels,omitempty"`
	Capabilities []string          `json:"capabilities,omitempty"`
}

// HandleAgentHeartbeat marks the agent online and updates version/last_seen.
// POST /agent/heartbeat
func (s *Server) HandleAgentHeartbeat(w http.ResponseWriter, r *http.Request) {
	agent, ok := AgentFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req agentHeartbeatRequest
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}

	if err := s.Store.ApplyAgentHello(r.Context(), agent.ID, req.Version, req.Labels, req.Capabilities); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to record heartbeat")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type agentResultItem struct {
	ID        string     `json:"id"`
	CheckID   int64      `json:"check_id"`
	OK        bool       `json:"ok"`
	LatencyMs int        `json:"latency_ms"`
	Message   string     `json:"message"`
	CheckedAt *time.Time `json:"checked_at"`
}

type agentResultsRequest struct {
	Results []agentResultItem `json:"results"`
}

// HandleAgentResults ingests a batch of probe results (idempotent by UUID).
// POST /agent/results
func (s *Server) HandleAgentResults(w http.ResponseWriter, r *http.Request) {
	agent, ok := AgentFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if s.Scheduler == nil {
		writeError(w, http.StatusServiceUnavailable, "scheduler not configured")
		return
	}

	var req agentResultsRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	if len(req.Results) == 0 {
		writeJSON(w, http.StatusOK, map[string]any{"acked": []string{}})
		return
	}

	acked := make([]string, 0, len(req.Results))
	for _, item := range req.Results {
		id := strings.TrimSpace(item.ID)
		if id == "" || item.CheckID == 0 {
			writeError(w, http.StatusBadRequest, "each result requires id and check_id")
			return
		}
		checkedAt := time.Now().UTC()
		if item.CheckedAt != nil && !item.CheckedAt.IsZero() {
			checkedAt = item.CheckedAt.UTC()
		}
		if err := s.Scheduler.IngestResult(r.Context(), store.InsertResultInput{
			ID:        id,
			CheckID:   item.CheckID,
			AgentID:   agent.ID,
			OK:        item.OK,
			LatencyMs: item.LatencyMs,
			Message:   item.Message,
			CheckedAt: checkedAt,
		}); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeError(w, http.StatusBadRequest, "unknown check_id")
				return
			}
			if errors.Is(err, store.ErrNotAssigned) {
				writeError(w, http.StatusForbidden, "check not assigned to this agent")
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to ingest result")
			return
		}
		acked = append(acked, id)
	}

	writeJSON(w, http.StatusOK, map[string]any{"acked": acked})
}
