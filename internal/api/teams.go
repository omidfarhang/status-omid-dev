package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/omidfarhang/status-omid-dev/internal/auth"
)

// HandleListTeams lists teams. Admins see all; others see memberships only.
// Optional limit/offset paginate; omit limit for the full accessible set.
func (s *Server) HandleListTeams(w http.ResponseWriter, r *http.Request) {
	limit, offset := parsePageParams(r)
	f := auth.ListTeamsFilter{Limit: limit, Offset: offset}
	if u, ok := UserFromContext(r.Context()); ok && !u.IsAdmin() {
		f.RestrictID = true
		f.OnlyIDs = u.TeamIDs
	}
	list, total, err := s.Auth.ListTeams(r.Context(), f)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list teams")
		return
	}
	writePage(w, list, total, limit, offset)
}

// HandleGetTeam returns one team.
func (s *Server) HandleGetTeam(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	t, err := s.Auth.GetTeam(r.Context(), id)
	if errors.Is(err, auth.ErrNotFound) {
		writeError(w, http.StatusNotFound, "team not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load team")
		return
	}
	tid := t.ID
	if !s.requireResourceAccess(w, r, &tid) {
		return
	}
	writeJSON(w, http.StatusOK, t)
}

type teamWriteRequest struct {
	Name        string  `json:"name"`
	Description string  `json:"description"`
	MemberIDs   []int64 `json:"member_ids"`
}

// HandleCreateTeam creates a team (admin only).
func (s *Server) HandleCreateTeam(w http.ResponseWriter, r *http.Request) {
	var req teamWriteRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	t, err := s.Auth.CreateTeam(r.Context(), strings.TrimSpace(req.Name), strings.TrimSpace(req.Description), req.MemberIDs)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, t)
}

// HandleUpdateTeam updates team metadata (admin only).
func (s *Server) HandleUpdateTeam(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var req teamWriteRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	t, err := s.Auth.UpdateTeam(r.Context(), id, strings.TrimSpace(req.Name), strings.TrimSpace(req.Description))
	if errors.Is(err, auth.ErrNotFound) {
		writeError(w, http.StatusNotFound, "team not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.MemberIDs != nil {
		if err := s.Auth.SetTeamMembers(r.Context(), id, req.MemberIDs); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		t, err = s.Auth.GetTeam(r.Context(), id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to reload team")
			return
		}
	}
	writeJSON(w, http.StatusOK, t)
}

type teamMembersRequest struct {
	MemberIDs []int64 `json:"member_ids"`
}

// HandlePutTeamMembers replaces team membership (admin only).
func (s *Server) HandlePutTeamMembers(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var req teamMembersRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	if err := s.Auth.SetTeamMembers(r.Context(), id, req.MemberIDs); errors.Is(err, auth.ErrNotFound) {
		writeError(w, http.StatusNotFound, "team not found")
		return
	} else if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	t, err := s.Auth.GetTeam(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load team")
		return
	}
	writeJSON(w, http.StatusOK, t)
}

// HandleDeleteTeam deletes a team (admin only).
func (s *Server) HandleDeleteTeam(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if err := s.Auth.DeleteTeam(r.Context(), id); errors.Is(err, auth.ErrNotFound) {
		writeError(w, http.StatusNotFound, "team not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete team")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
