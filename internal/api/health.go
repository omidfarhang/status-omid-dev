package api

import (
	"net/http"

	"github.com/omidfarhang/status-omid-dev/internal/ha"
)

// HandleHealthz is an unauthenticated liveness/readiness probe for load balancers.
// Reports HA leadership so operators can see which replica runs singleton workers.
func (s *Server) HandleHealthz(w http.ResponseWriter, r *http.Request) {
	st := ha.Status{Leader: true, Dialect: "sqlite"}
	if s.HA != nil {
		st = s.HA.Snapshot()
	} else if s.DB != nil {
		st.Dialect = s.DB.Dialect.String()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"ha_enabled":  st.Enabled,
		"instance_id": st.InstanceID,
		"leader":      st.Leader,
		"dialect":     st.Dialect,
	})
}
