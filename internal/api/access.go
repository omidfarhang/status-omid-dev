package api

import (
	"net/http"

	"github.com/omidfarhang/status-omid-dev/internal/auth"
	"github.com/omidfarhang/status-omid-dev/internal/models"
)

func filterChecksForUser(u *models.User, list []models.Check) []models.Check {
	if u == nil || u.IsAdmin() {
		return list
	}
	out := make([]models.Check, 0, len(list))
	for _, c := range list {
		if auth.CanAccessTeam(u, c.TeamID) {
			out = append(out, c)
		}
	}
	return out
}

func filterAgentsForUser(u *models.User, list []models.Agent) []models.Agent {
	if u == nil || u.IsAdmin() {
		return list
	}
	out := make([]models.Agent, 0, len(list))
	for _, a := range list {
		if auth.CanAccessTeam(u, a.TeamID) {
			out = append(out, a)
		}
	}
	return out
}

func (s *Server) requireResourceAccess(w http.ResponseWriter, r *http.Request, teamID *int64) bool {
	u, ok := UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return false
	}
	if !auth.CanAccessTeam(u, teamID) {
		writeError(w, http.StatusNotFound, "not found")
		return false
	}
	return true
}
