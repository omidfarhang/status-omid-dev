package api

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"net/http"
	"net/mail"
	"strings"

	"github.com/omidfarhang/status-omid-dev/internal/auth"
	"github.com/omidfarhang/status-omid-dev/internal/models"
)

type setupRequest struct {
	Username   string `json:"username"`
	Password   string `json:"password"`
	SetupToken string `json:"setup_token"`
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

type setupStatusResponse struct {
	NeedsSetup         bool `json:"needs_setup"`
	SetupTokenRequired bool `json:"setup_token_required"`
}

// HandleSetupStatus reports whether bootstrap is required.
func (s *Server) HandleSetupStatus(w http.ResponseWriter, r *http.Request) {
	needs, err := s.Auth.NeedsSetup(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to check setup status")
		return
	}
	writeJSON(w, http.StatusOK, setupStatusResponse{
		NeedsSetup:         needs,
		SetupTokenRequired: needs && s.Cfg.SetupToken != "",
	})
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

	if s.Cfg.SetupToken != "" && !setupTokenEqual(s.Cfg.SetupToken, req.SetupToken) {
		logAuthFail(r, "setup_token")
		writeError(w, http.StatusForbidden, "invalid setup token")
		return
	}

	user, err := s.Auth.BootstrapAdmin(r.Context(), req.Username, req.Password)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, auth.ErrSetupCompleted) {
			status = http.StatusConflict
		}
		writeError(w, status, err.Error())
		return
	}

	token, _, err := s.Auth.CreateSession(r.Context(), user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create session")
		return
	}
	s.setSessionCookie(w, token)
	s.issueCSRFCookie(w)
	writeJSON(w, http.StatusCreated, meResponse{
		User:          user,
		NeedsSetup:    false,
		Authenticated: true,
	})
}

// setupTokenEqual compares setup tokens in constant time (via SHA-256 digests).
func setupTokenEqual(want, got string) bool {
	wa := sha256.Sum256([]byte(want))
	ga := sha256.Sum256([]byte(got))
	return subtle.ConstantTimeCompare(wa[:], ga[:]) == 1
}

// HandleLogin authenticates with username/password and sets a session cookie.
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

	if s.loginLockout != nil && s.loginLockout.locked(req.Username) {
		writeError(w, http.StatusTooManyRequests, "too many failed login attempts; try again later")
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

	sso, err := s.Auth.GetSSOConfig(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "login failed")
		return
	}
	if !sso.LocalLoginEnabled {
		writeError(w, http.StatusForbidden, "local password login is disabled; use SSO")
		return
	}

	user, err := s.Auth.GetUserByUsername(r.Context(), req.Username)
	if err != nil {
		if errors.Is(err, auth.ErrNotFound) {
			if s.loginLockout != nil {
				s.loginLockout.recordFailure(req.Username)
			}
			logAuthFail(r, "password")
			writeError(w, http.StatusUnauthorized, "invalid username or password")
			return
		}
		writeError(w, http.StatusInternalServerError, "login failed")
		return
	}
	if user.Disabled {
		if s.loginLockout != nil {
			s.loginLockout.recordFailure(req.Username)
		}
		logAuthFail(r, "password")
		writeError(w, http.StatusUnauthorized, "invalid username or password")
		return
	}
	if user.PasswordHash == "" || !auth.CheckPassword(user.PasswordHash, req.Password) {
		if s.loginLockout != nil {
			s.loginLockout.recordFailure(req.Username)
		}
		logAuthFail(r, "password")
		writeError(w, http.StatusUnauthorized, "invalid username or password")
		return
	}
	if s.loginLockout != nil {
		s.loginLockout.clearFailures(req.Username)
	}

	hasMFA, err := s.Auth.UserHasMFA(r.Context(), user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "login failed")
		return
	}
	if hasMFA {
		methods, err := s.Auth.MFAMethodsForUser(r.Context(), user.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "login failed")
			return
		}
		mfaToken, err := s.Auth.CreateMFAPending(r.Context(), user.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "login failed")
			return
		}
		writeJSON(w, http.StatusOK, loginResponse{
			NeedsSetup:    false,
			Authenticated: false,
			MFARequired:   true,
			MFAToken:      mfaToken,
			MFAMethods:    methods,
		})
		return
	}

	token, _, err := s.Auth.CreateSession(r.Context(), user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create session")
		return
	}
	s.setSessionCookie(w, token)
	s.issueCSRFCookie(w)
	writeJSON(w, http.StatusOK, loginResponse{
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

type updateMeRequest struct {
	DisplayName *string `json:"display_name"`
	Email       *string `json:"email"`
}

// HandleUpdateMe patches the authenticated user's display name and/or email.
func (s *Server) HandleUpdateMe(w http.ResponseWriter, r *http.Request) {
	u, ok := UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req updateMeRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	if req.DisplayName == nil && req.Email == nil {
		writeError(w, http.StatusBadRequest, "display_name or email is required")
		return
	}

	in := auth.UpdateUserInput{}
	if req.DisplayName != nil {
		trimmed := strings.TrimSpace(*req.DisplayName)
		in.DisplayName = &trimmed
	}
	if req.Email != nil {
		if u.AuthProvider != "" && u.AuthProvider != models.AuthProviderLocal {
			writeError(w, http.StatusBadRequest, "email is managed by your identity provider")
			return
		}
		trimmed := strings.TrimSpace(*req.Email)
		if trimmed != "" {
			if _, err := mail.ParseAddress(trimmed); err != nil {
				writeError(w, http.StatusBadRequest, "invalid email address")
				return
			}
			if !strings.EqualFold(trimmed, u.Email) {
				taken, err := s.Auth.EmailTakenByOther(r.Context(), trimmed, u.ID)
				if err != nil {
					writeError(w, http.StatusInternalServerError, "failed to check email")
					return
				}
				if taken {
					writeError(w, http.StatusBadRequest, "email is already in use")
					return
				}
			}
		}
		in.Email = &trimmed
	}

	updated, err := s.Auth.UpdateUser(r.Context(), u.ID, in)
	if errors.Is(err, auth.ErrNotFound) {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

// HandleChangePassword updates the authenticated admin's password.
func (s *Server) HandleChangePassword(w http.ResponseWriter, r *http.Request) {
	u, ok := UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req changePasswordRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	if req.CurrentPassword == "" || req.NewPassword == "" {
		writeError(w, http.StatusBadRequest, "current_password and new_password are required")
		return
	}
	if u.PasswordHash == "" {
		writeError(w, http.StatusBadRequest, "account has no local password; ask an admin to set one or use SSO")
		return
	}
	if !auth.CheckPassword(u.PasswordHash, req.CurrentPassword) {
		writeError(w, http.StatusUnauthorized, "current password is incorrect")
		return
	}

	hash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.Auth.UpdatePassword(r.Context(), u.ID, hash); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update password")
		return
	}

	// Invalidate every existing session so a stolen cookie cannot outlive the password change.
	_ = s.Auth.DeleteSessionsForUser(r.Context(), u.ID)
	token, _, err := s.Auth.CreateSession(r.Context(), u.ID)
	if err != nil {
		s.clearSessionCookie(w)
		writeError(w, http.StatusInternalServerError, "password updated but failed to create session; please log in again")
		return
	}
	s.setSessionCookie(w, token)
	s.issueCSRFCookie(w)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
