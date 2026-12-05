package api

import (
	"context"
	"net/http"
	"strings"

	"github.com/omidfarhang/status-omid-dev/internal/auth"
	"github.com/omidfarhang/status-omid-dev/internal/models"
)

const samlRequestCookie = "status_saml_req"

// HandleSSOStatus returns which login methods are available (public).
func (s *Server) HandleSSOStatus(w http.ResponseWriter, r *http.Request) {
	st, err := s.Auth.PublicSSOStatus(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load sso status")
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// HandleGetSSOConfig returns SSO settings (admin; secrets redacted).
func (s *Server) HandleGetSSOConfig(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.Auth.GetSSOConfig(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load sso config")
		return
	}
	writeJSON(w, http.StatusOK, auth.RedactSSOConfig(cfg))
}

// HandlePutSSOConfig updates SSO settings (admin).
func (s *Server) HandlePutSSOConfig(w http.ResponseWriter, r *http.Request) {
	var patch models.SSOConfig
	if err := decodeJSON(r, &patch); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	existing, err := s.Auth.GetSSOConfig(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load sso config")
		return
	}
	merged := auth.MergeSSOConfig(existing, patch)
	publicURL := s.publicURL()
	saved, err := s.Auth.SaveSSOConfig(r.Context(), merged, publicURL)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if s.OIDC != nil {
		s.OIDC.Invalidate()
	}
	if s.SAML != nil {
		s.SAML.Invalidate()
	}
	writeJSON(w, http.StatusOK, auth.RedactSSOConfig(saved))
}

// publicURL returns the instance base URL for SSO callbacks: settings.public_url,
// then PUBLIC_URL env (Cfg), then localhost. Same precedence as branding absolutization.
func (s *Server) publicURL() string {
	if s.Store != nil {
		if u := strings.TrimSpace(s.Store.GetSetting(context.Background(), "public_url")); u != "" {
			return strings.TrimRight(u, "/")
		}
	}
	if s.Cfg.PublicURL != "" {
		return strings.TrimRight(s.Cfg.PublicURL, "/")
	}
	return "http://localhost:8080"
}

func (s *Server) oidcRedirectURL() string {
	return s.publicURL() + "/api/auth/oidc/callback"
}

// HandleOIDCStart redirects to the OIDC IdP.
func (s *Server) HandleOIDCStart(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.Auth.GetSSOConfig(r.Context())
	if err != nil || !cfg.OIDC.Enabled {
		writeError(w, http.StatusBadRequest, "OIDC is not enabled")
		return
	}
	if s.OIDC == nil {
		writeError(w, http.StatusInternalServerError, "OIDC not configured")
		return
	}
	url, err := s.OIDC.BeginLogin(r.Context(), cfg, s.oidcRedirectURL())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	http.Redirect(w, r, url, http.StatusFound)
}

// HandleOIDCCallback completes the OIDC login.
func (s *Server) HandleOIDCCallback(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.Auth.GetSSOConfig(r.Context())
	if err != nil || !cfg.OIDC.Enabled {
		http.Redirect(w, r, "/admin/login?error=oidc_disabled", http.StatusFound)
		return
	}
	if errParam := r.URL.Query().Get("error"); errParam != "" {
		http.Redirect(w, r, "/admin/login?error="+errParam, http.StatusFound)
		return
	}
	code := r.URL.Query().Get("code")
	state := r.URL.Query().Get("state")
	id, err := s.OIDC.CompleteLogin(r.Context(), cfg, s.oidcRedirectURL(), code, state)
	if err != nil {
		http.Redirect(w, r, "/admin/login?error=oidc_failed", http.StatusFound)
		return
	}
	username := auth.UsernameFromOIDC(id.PreferredUsername, id.Email, id.Subject)
	u, err := s.Auth.FindOrCreateSSOUser(r.Context(), models.AuthProviderOIDC, id.Subject, username, id.Email, id.Name, cfg.DefaultRole, id.EmailVerified)
	if err != nil {
		http.Redirect(w, r, "/admin/login?error=provision_failed", http.StatusFound)
		return
	}
	token, _, err := s.Auth.CreateSession(r.Context(), u.ID)
	if err != nil {
		http.Redirect(w, r, "/admin/login?error=session_failed", http.StatusFound)
		return
	}
	s.setSessionCookie(w, token)
	http.Redirect(w, r, "/admin", http.StatusFound)
}

// HandleSAMLMetadata serves SP metadata XML.
func (s *Server) HandleSAMLMetadata(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.Auth.GetSSOConfig(r.Context())
	if err != nil || !cfg.SAML.Enabled {
		writeError(w, http.StatusBadRequest, "SAML is not enabled")
		return
	}
	raw, err := s.SAML.MetadataXML(r.Context(), cfg, s.publicURL())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/samlmetadata+xml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

// HandleSAMLLogin starts SP-initiated SAML login.
func (s *Server) HandleSAMLLogin(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.Auth.GetSSOConfig(r.Context())
	if err != nil || !cfg.SAML.Enabled {
		writeError(w, http.StatusBadRequest, "SAML is not enabled")
		return
	}
	req, err := s.SAML.MakeAuthRequest(r.Context(), cfg, s.publicURL(), "")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     samlRequestCookie,
		Value:    req.RequestID,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.Cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   600,
	})
	http.Redirect(w, r, req.RedirectURL, http.StatusFound)
}

// HandleSAMLACS handles the assertion consumer service POST.
func (s *Server) HandleSAMLACS(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.Auth.GetSSOConfig(r.Context())
	if err != nil || !cfg.SAML.Enabled {
		http.Redirect(w, r, "/admin/login?error=saml_disabled", http.StatusFound)
		return
	}
	var possible []string
	if c, err := r.Cookie(samlRequestCookie); err == nil && c.Value != "" {
		possible = append(possible, c.Value)
	}
	possible = append(possible, "") // IDP-initiated
	subject, email, display, err := s.SAML.ParseACS(r.Context(), cfg, s.publicURL(), r, possible)
	if err != nil {
		http.Redirect(w, r, "/admin/login?error=saml_failed", http.StatusFound)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     samlRequestCookie,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		MaxAge:   -1,
	})
	username := email
	if username == "" {
		username = subject
	}
	// SAML emails come from the trusted IdP assertion (no separate email_verified claim).
	u, err := s.Auth.FindOrCreateSSOUser(r.Context(), models.AuthProviderSAML, subject, username, email, display, cfg.DefaultRole, true)
	if err != nil {
		http.Redirect(w, r, "/admin/login?error=provision_failed", http.StatusFound)
		return
	}
	token, _, err := s.Auth.CreateSession(r.Context(), u.ID)
	if err != nil {
		http.Redirect(w, r, "/admin/login?error=session_failed", http.StatusFound)
		return
	}
	s.setSessionCookie(w, token)
	http.Redirect(w, r, "/admin", http.StatusFound)
}
