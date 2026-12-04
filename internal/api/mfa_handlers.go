package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/omidfarhang/status-omid-dev/internal/auth"
	"github.com/omidfarhang/status-omid-dev/internal/models"
)

type loginResponse struct {
	User          *models.User `json:"user,omitempty"`
	NeedsSetup    bool         `json:"needs_setup"`
	Authenticated bool         `json:"authenticated"`
	MFARequired   bool         `json:"mfa_required,omitempty"`
	MFAToken      string       `json:"mfa_token,omitempty"`
	MFAMethods    []string     `json:"mfa_methods,omitempty"`
}

type mfaVerifyRequest struct {
	MFAToken string `json:"mfa_token"`
	Code     string `json:"code"`
}

type passwordConfirmRequest struct {
	Password string `json:"password"`
}

type totpConfirmRequest struct {
	Code string `json:"code"`
}

type webauthnBeginResponse struct {
	SessionID string          `json:"session_id"`
	PublicKey json.RawMessage `json:"publicKey"`
}

type webauthnRegisterFinishRequest struct {
	SessionID  string          `json:"session_id"`
	Name       string          `json:"name"`
	Credential json.RawMessage `json:"credential"`
}

type webauthnLoginFinishRequest struct {
	MFAToken   string          `json:"mfa_token"`
	SessionID  string          `json:"session_id"`
	Credential json.RawMessage `json:"credential"`
}

// HandleGetMFAStatus returns the current user's 2FA enrollment overview.
func (s *Server) HandleGetMFAStatus(w http.ResponseWriter, r *http.Request) {
	u, ok := UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	st, err := s.Auth.GetMFAStatus(r.Context(), u)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load 2FA status")
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// HandleTOTPBegin starts authenticator-app enrollment (QR + secret).
func (s *Server) HandleTOTPBegin(w http.ResponseWriter, r *http.Request) {
	u, ok := UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if u.PasswordHash == "" {
		writeError(w, http.StatusBadRequest, "local password required to enroll TOTP")
		return
	}
	res, err := s.Auth.BeginTOTPEnrollment(r.Context(), u)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// HandleTOTPConfirm verifies the first code and enables TOTP; returns recovery codes once.
func (s *Server) HandleTOTPConfirm(w http.ResponseWriter, r *http.Request) {
	u, ok := UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var req totpConfirmRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	codes, err := s.Auth.ConfirmTOTPEnrollment(r.Context(), u.ID, req.Code)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":         "ok",
		"recovery_codes": codes,
	})
}

// HandleTOTPDisable turns off TOTP after password confirmation.
func (s *Server) HandleTOTPDisable(w http.ResponseWriter, r *http.Request) {
	u, ok := UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var req passwordConfirmRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	if u.PasswordHash == "" || !auth.CheckPassword(u.PasswordHash, req.Password) {
		writeError(w, http.StatusUnauthorized, "password is incorrect")
		return
	}
	if err := s.Auth.DisableTOTP(r.Context(), u.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to disable TOTP")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// HandleRegenerateRecoveryCodes replaces unused recovery codes after password confirmation.
func (s *Server) HandleRegenerateRecoveryCodes(w http.ResponseWriter, r *http.Request) {
	u, ok := UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var req passwordConfirmRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	if u.PasswordHash == "" || !auth.CheckPassword(u.PasswordHash, req.Password) {
		writeError(w, http.StatusUnauthorized, "password is incorrect")
		return
	}
	has, err := s.Auth.UserHasMFA(r.Context(), u.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to check 2FA")
		return
	}
	if !has {
		writeError(w, http.StatusBadRequest, "enable TOTP or a passkey before generating recovery codes")
		return
	}
	codes, err := s.Auth.ReplaceRecoveryCodes(r.Context(), u.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to regenerate recovery codes")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":         "ok",
		"recovery_codes": codes,
	})
}

// HandleWebAuthnRegisterBegin starts passkey registration for the signed-in user.
func (s *Server) HandleWebAuthnRegisterBegin(w http.ResponseWriter, r *http.Request) {
	u, ok := UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if u.PasswordHash == "" {
		writeError(w, http.StatusBadRequest, "local password required to enroll passkeys")
		return
	}
	wa, err := auth.NewWebAuthn(s.Cfg.PublicURL)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "webauthn not configured")
		return
	}
	wu, err := s.Auth.LoadWebAuthnUser(r.Context(), u.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load user")
		return
	}
	creation, session, err := wa.BeginRegistration(wu,
		webauthn.WithResidentKeyRequirement(protocol.ResidentKeyRequirementPreferred),
	)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	sid, err := s.Auth.SaveWebAuthnSession(r.Context(), u.ID, auth.WebAuthnPurposeRegister, session)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to store webauthn session")
		return
	}
	pk, err := json.Marshal(creation.Response)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to encode options")
		return
	}
	writeJSON(w, http.StatusOK, webauthnBeginResponse{SessionID: sid, PublicKey: pk})
}

// HandleWebAuthnRegisterFinish completes passkey registration.
func (s *Server) HandleWebAuthnRegisterFinish(w http.ResponseWriter, r *http.Request) {
	u, ok := UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if u.PasswordHash == "" {
		writeError(w, http.StatusBadRequest, "local password required to enroll passkeys")
		return
	}
	var req webauthnRegisterFinishRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	session, err := s.Auth.TakeWebAuthnSession(r.Context(), req.SessionID, u.ID, auth.WebAuthnPurposeRegister)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid or expired webauthn session")
		return
	}
	wa, err := auth.NewWebAuthn(s.Cfg.PublicURL)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "webauthn not configured")
		return
	}
	parsed, err := auth.ParseCreationResponse(req.Credential)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid credential")
		return
	}
	wu, err := s.Auth.LoadWebAuthnUser(r.Context(), u.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load user")
		return
	}
	cred, err := wa.CreateCredential(wu, *session, parsed)
	if err != nil {
		writeError(w, http.StatusBadRequest, "passkey registration failed")
		return
	}
	id, err := s.Auth.SaveWebAuthnCredential(r.Context(), u.ID, req.Name, cred)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save passkey")
		return
	}

	out := map[string]any{
		"status": "ok",
		"id":     id,
	}
	left, _ := s.Auth.CountUnusedRecoveryCodes(r.Context(), u.ID)
	if left == 0 {
		codes, err := s.Auth.ReplaceRecoveryCodes(r.Context(), u.ID)
		if err == nil {
			out["recovery_codes"] = codes
		}
	}
	writeJSON(w, http.StatusCreated, out)
}

// HandleWebAuthnDelete removes a registered passkey after password confirmation.
func (s *Server) HandleWebAuthnDelete(w http.ResponseWriter, r *http.Request) {
	u, ok := UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid credential id")
		return
	}
	var req passwordConfirmRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	if u.PasswordHash == "" || !auth.CheckPassword(u.PasswordHash, req.Password) {
		writeError(w, http.StatusUnauthorized, "password is incorrect")
		return
	}
	if err := s.Auth.DeleteWebAuthnCredential(r.Context(), u.ID, id); err != nil {
		if errors.Is(err, auth.ErrNotFound) {
			writeError(w, http.StatusNotFound, "passkey not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete passkey")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// HandleMFAVerifyTOTP completes password login with a TOTP or recovery code.
func (s *Server) HandleMFAVerifyTOTP(w http.ResponseWriter, r *http.Request) {
	var req mfaVerifyRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	req.MFAToken = strings.TrimSpace(req.MFAToken)
	req.Code = strings.TrimSpace(req.Code)
	if req.MFAToken == "" || req.Code == "" {
		writeError(w, http.StatusBadRequest, "mfa_token and code are required")
		return
	}
	u, err := s.Auth.PeekMFAPending(r.Context(), req.MFAToken)
	if err != nil {
		logAuthFail(r, "mfa")
		writeError(w, http.StatusUnauthorized, "invalid or expired mfa token")
		return
	}

	if err := s.Auth.VerifyTOTPCode(r.Context(), u.ID, req.Code); err != nil {
		if err := s.Auth.ConsumeRecoveryCode(r.Context(), u.ID, req.Code); err != nil {
			logAuthFail(r, "mfa")
			writeError(w, http.StatusUnauthorized, "invalid authenticator or recovery code")
			return
		}
	}
	if _, err := s.Auth.ConsumeMFAPending(r.Context(), req.MFAToken); err != nil {
		logAuthFail(r, "mfa")
		writeError(w, http.StatusUnauthorized, "invalid or expired mfa token")
		return
	}
	s.completeLogin(w, r.Context(), u)
}

// HandleWebAuthnLoginBegin starts a passkey assertion during MFA.
func (s *Server) HandleWebAuthnLoginBegin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		MFAToken string `json:"mfa_token"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	u, err := s.Auth.PeekMFAPending(r.Context(), strings.TrimSpace(req.MFAToken))
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid or expired mfa token")
		return
	}
	wa, err := auth.NewWebAuthn(s.Cfg.PublicURL)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "webauthn not configured")
		return
	}
	wu, err := s.Auth.LoadWebAuthnUser(r.Context(), u.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load user")
		return
	}
	if len(wu.Credentials) == 0 {
		writeError(w, http.StatusBadRequest, "no passkeys registered")
		return
	}
	assertion, session, err := wa.BeginLogin(wu)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	sid, err := s.Auth.SaveWebAuthnSession(r.Context(), u.ID, auth.WebAuthnPurposeLogin, session)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to store webauthn session")
		return
	}
	pk, err := json.Marshal(assertion.Response)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to encode options")
		return
	}
	writeJSON(w, http.StatusOK, webauthnBeginResponse{SessionID: sid, PublicKey: pk})
}

// HandleWebAuthnLoginFinish completes password login with a passkey assertion.
func (s *Server) HandleWebAuthnLoginFinish(w http.ResponseWriter, r *http.Request) {
	var req webauthnLoginFinishRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	u, err := s.Auth.PeekMFAPending(r.Context(), strings.TrimSpace(req.MFAToken))
	if err != nil {
		logAuthFail(r, "webauthn")
		writeError(w, http.StatusUnauthorized, "invalid or expired mfa token")
		return
	}
	session, err := s.Auth.TakeWebAuthnSession(r.Context(), req.SessionID, u.ID, auth.WebAuthnPurposeLogin)
	if err != nil {
		logAuthFail(r, "webauthn")
		writeError(w, http.StatusUnauthorized, "invalid or expired webauthn session")
		return
	}
	wa, err := auth.NewWebAuthn(s.Cfg.PublicURL)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "webauthn not configured")
		return
	}
	parsed, err := auth.ParseAssertionResponse(req.Credential)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid credential")
		return
	}
	wu, err := s.Auth.LoadWebAuthnUser(r.Context(), u.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load user")
		return
	}
	cred, err := wa.ValidateLogin(wu, *session, parsed)
	if err != nil {
		logAuthFail(r, "webauthn")
		writeError(w, http.StatusUnauthorized, "passkey verification failed")
		return
	}
	_ = s.Auth.UpdateWebAuthnCredentialSignCount(r.Context(), u.ID, cred)
	if _, err := s.Auth.ConsumeMFAPending(r.Context(), req.MFAToken); err != nil {
		logAuthFail(r, "webauthn")
		writeError(w, http.StatusUnauthorized, "invalid or expired mfa token")
		return
	}
	s.completeLogin(w, r.Context(), u)
}

func (s *Server) completeLogin(w http.ResponseWriter, ctx context.Context, u *models.User) {
	token, _, err := s.Auth.CreateSession(ctx, u.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create session")
		return
	}
	s.setSessionCookie(w, token)
	s.issueCSRFCookie(w)
	writeJSON(w, http.StatusOK, loginResponse{
		User:          u,
		NeedsSetup:    false,
		Authenticated: true,
	})
}
