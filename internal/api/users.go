package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/omidfarhang/status-omid-dev/internal/auth"
	"github.com/omidfarhang/status-omid-dev/internal/models"
)

// HandleListUsers returns users (admin only). Optional limit/offset paginate.
func (s *Server) HandleListUsers(w http.ResponseWriter, r *http.Request) {
	limit, offset := parsePageParams(r)
	list, total, err := s.Auth.ListUsers(r.Context(), auth.ListUsersFilter{Limit: limit, Offset: offset})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list users")
		return
	}
	writePage(w, list, total, limit, offset)
}

// HandleGetUser returns one user (admin, or self).
func (s *Server) HandleGetUser(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	caller, ok := UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if !caller.IsAdmin() && caller.ID != id {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	u, err := s.Auth.GetUserByID(r.Context(), id)
	if errors.Is(err, auth.ErrNotFound) {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load user")
		return
	}
	writeJSON(w, http.StatusOK, u)
}

type createUserRequest struct {
	Username    string `json:"username"`
	Password    string `json:"password"`
	Role        string `json:"role"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
}

// HandleCreateUser creates a local user (admin only).
func (s *Server) HandleCreateUser(w http.ResponseWriter, r *http.Request) {
	var req createUserRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	u, err := s.Auth.CreateUser(r.Context(), auth.CreateUserInput{
		Username:     strings.TrimSpace(req.Username),
		Password:     req.Password,
		Role:         strings.TrimSpace(req.Role),
		Email:        strings.TrimSpace(req.Email),
		DisplayName:  strings.TrimSpace(req.DisplayName),
		AuthProvider: models.AuthProviderLocal,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, u)
}

type updateUserRequest struct {
	Username    *string `json:"username"`
	Role        *string `json:"role"`
	Email       *string `json:"email"`
	DisplayName *string `json:"display_name"`
	Disabled    *bool   `json:"disabled"`
	Password    *string `json:"password"`
}

// HandleUpdateUser patches a user (admin only).
func (s *Server) HandleUpdateUser(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var req updateUserRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	u, err := s.Auth.UpdateUser(r.Context(), id, auth.UpdateUserInput{
		Username:    req.Username,
		Role:        req.Role,
		Email:       req.Email,
		DisplayName: req.DisplayName,
		Disabled:    req.Disabled,
		Password:    req.Password,
	})
	if errors.Is(err, auth.ErrNotFound) {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if (req.Disabled != nil && *req.Disabled) || (req.Password != nil && *req.Password != "") {
		_ = s.Auth.DeleteSessionsForUser(r.Context(), id)
	}
	writeJSON(w, http.StatusOK, u)
}

// HandleDeleteUser removes a user (admin only).
func (s *Server) HandleDeleteUser(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	caller, ok := UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if caller.ID == id {
		writeError(w, http.StatusBadRequest, "cannot delete your own account")
		return
	}
	if err := s.Auth.DeleteUser(r.Context(), id); errors.Is(err, auth.ErrNotFound) {
		writeError(w, http.StatusNotFound, "user not found")
		return
	} else if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
