package api

import (
	"net/http"
	"sort"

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

func accessibleCheckIDs(checks []models.Check) map[int64]struct{} {
	out := make(map[int64]struct{}, len(checks))
	for _, c := range checks {
		out[c.ID] = struct{}{}
	}
	return out
}

// scopeMaintenanceWindow strips inaccessible check IDs. Returns false when the
// window only references forbidden checks (caller should hide it). Empty
// CheckIDs means "all checks" and stays visible.
func scopeMaintenanceWindow(w models.MaintenanceWindow, allowed map[int64]struct{}) (models.MaintenanceWindow, bool) {
	if len(w.CheckIDs) == 0 {
		return w, true
	}
	filtered := make([]int64, 0, len(w.CheckIDs))
	for _, id := range w.CheckIDs {
		if _, ok := allowed[id]; ok {
			filtered = append(filtered, id)
		}
	}
	if len(filtered) == 0 {
		return w, false
	}
	w.CheckIDs = filtered
	return w, true
}

func filterMaintenanceForUser(u *models.User, list []models.MaintenanceWindow, allowed map[int64]struct{}) []models.MaintenanceWindow {
	if u == nil || u.IsAdmin() {
		return list
	}
	out := make([]models.MaintenanceWindow, 0, len(list))
	for _, w := range list {
		scoped, ok := scopeMaintenanceWindow(w, allowed)
		if !ok {
			continue
		}
		out = append(out, scoped)
	}
	return out
}

func rebuildOverviewCounts(ov *models.Overview, checks []models.Check, agents []models.Agent) {
	ov.ChecksUp = 0
	ov.ChecksDown = 0
	ov.ChecksWarn = 0
	ov.ChecksUnknown = 0
	ov.ChecksMaintenance = 0
	for _, c := range checks {
		switch c.State {
		case models.StateUp:
			ov.ChecksUp++
		case models.StateDown:
			ov.ChecksDown++
		case models.StateWarn:
			ov.ChecksWarn++
		case models.StateUnknown:
			ov.ChecksUnknown++
		case models.StateMaintenance:
			ov.ChecksMaintenance++
		}
	}
	ov.AgentsOnline = 0
	ov.AgentsOffline = 0
	for _, a := range agents {
		if a.Online {
			ov.AgentsOnline++
		} else {
			ov.AgentsOffline++
		}
	}
}

func topProblemsFromChecks(checks []models.Check, limit int) []models.Check {
	if limit <= 0 {
		limit = 5
	}
	problems := make([]models.Check, 0, len(checks))
	for _, c := range checks {
		switch c.State {
		case models.StateDown, models.StateWarn, models.StateUnknown:
			problems = append(problems, c)
		}
	}
	sort.SliceStable(problems, func(i, j int) bool {
		pi, pj := problemRank(problems[i].State), problemRank(problems[j].State)
		if pi != pj {
			return pi < pj
		}
		return problems[i].Name < problems[j].Name
	})
	if len(problems) > limit {
		problems = problems[:limit]
	}
	if problems == nil {
		problems = []models.Check{}
	}
	return problems
}

func problemRank(state string) int {
	switch state {
	case models.StateDown:
		return 0
	case models.StateWarn:
		return 1
	default:
		return 2
	}
}
