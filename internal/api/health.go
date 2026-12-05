package api

import (
	"context"
	"net/http"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/ha"
	"github.com/omidfarhang/status-omid-dev/internal/version"
)

const healthPingTimeout = 2 * time.Second

// HandleHealthz is an unauthenticated readiness probe for load balancers.
// Pings the database and reports HA leadership so operators can see which
// replica runs singleton workers. Returns 503 when the DB is unreachable.
func (s *Server) HandleHealthz(w http.ResponseWriter, r *http.Request) {
	st := ha.Status{Leader: true, Dialect: "sqlite"}
	if s.HA != nil {
		st = s.HA.Snapshot()
	} else if s.DB != nil {
		st.Dialect = s.DB.Dialect.String()
	}

	body := map[string]any{
		"ok":          true,
		"version":     version.Version,
		"ha_enabled":  st.Enabled,
		"instance_id": st.InstanceID,
		"leader":      st.Leader,
		"dialect":     st.Dialect,
	}

	if s.DB != nil {
		ctx, cancel := context.WithTimeout(r.Context(), healthPingTimeout)
		defer cancel()
		if err := s.DB.SQL.PingContext(ctx); err != nil {
			body["ok"] = false
			body["db"] = "unavailable"
			writeJSON(w, http.StatusServiceUnavailable, body)
			return
		}
		body["db"] = "ok"
	}

	writeJSON(w, http.StatusOK, body)
}
