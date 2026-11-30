package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/omidfarhang/status-omid-dev/internal/auth"
	"github.com/omidfarhang/status-omid-dev/internal/models"
)

type setupRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type meResponse struct {
	User          *models.User `json:"user,omitempty"`
	NeedsSetup    bool         `json:"needs_setup"`
	Authenticated bool         `json:"authenticated"`
}

// HandleSetupStatus reports whether bootstrap is required.
func (s *Server) HandleSetupStatus(w http.ResponseWriter, r *http.Request) {
	needs, err := s.Auth.NeedsSetup(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to check setup status")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"needs_setup": needs})
}

// HandleSetup creates the first admin account.
func (s *Server) HandleSetup(w http.ResponseWriter, r *http.Request) {
	var req setupRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if req.Username == "" || req.Password == "" {
		writeError(w, http.StatusBadRequest, "username and password are required")
		return
	}

	user, err := s.Auth.BootstrapAdmin(r.Context(), req.Username, req.Password)
	if err != nil {
		msg := err.Error()
		status := http.StatusBadRequest
		if strings.Contains(msg, "already completed") {
			status = http.StatusConflict
		}
		writeError(w, status, msg)
		return
	}

	token, _, err := s.Auth.CreateSession(r.Context(), user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create session")
		return
	}
	s.setSessionCookie(w, token)
	writeJSON(w, http.StatusCreated, meResponse{
		User:          user,
		NeedsSetup:    false,
		Authenticated: true,
	})
}

// HandleLogin authenticates an admin and sets a session cookie.
func (s *Server) HandleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if req.Username == "" || req.Password == "" {
		writeError(w, http.StatusBadRequest, "username and password are required")
		return
	}

	needs, err := s.Auth.NeedsSetup(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to check setup status")
		return
	}
	if needs {
		writeError(w, http.StatusConflict, "setup required")
		return
	}

	user, err := s.Auth.GetUserByUsername(r.Context(), req.Username)
	if err != nil {
		if errors.Is(err, auth.ErrNotFound) {
			writeError(w, http.StatusUnauthorized, "invalid username or password")
			return
		}
		writeError(w, http.StatusInternalServerError, "login failed")
		return
	}
	if !auth.CheckPassword(user.PasswordHash, req.Password) {
		writeError(w, http.StatusUnauthorized, "invalid username or password")
		return
	}

	token, _, err := s.Auth.CreateSession(r.Context(), user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create session")
		return
	}
	s.setSessionCookie(w, token)
	writeJSON(w, http.StatusOK, meResponse{
		User:          user,
		NeedsSetup:    false,
		Authenticated: true,
	})
}

// HandleLogout clears the session cookie.
func (s *Server) HandleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(s.Cfg.CookieName); err == nil && c.Value != "" {
		_ = s.Auth.DeleteSessionByToken(r.Context(), c.Value)
	}
	s.clearSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// HandleMe returns the current user or setup/auth state.
func (s *Server) HandleMe(w http.ResponseWriter, r *http.Request) {
	needs, err := s.Auth.NeedsSetup(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to check setup status")
		return
	}
	if needs {
		writeJSON(w, http.StatusOK, meResponse{NeedsSetup: true, Authenticated: false})
		return
	}

	user, err := s.currentUser(r)
	if err != nil {
		writeJSON(w, http.StatusOK, meResponse{NeedsSetup: false, Authenticated: false})
		return
	}
	writeJSON(w, http.StatusOK, meResponse{
		User:          user,
		NeedsSetup:    false,
		Authenticated: true,
	})
}
