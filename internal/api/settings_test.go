package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/omidfarhang/status-omid-dev/internal/auth"
)

func TestGetSettingsOmitsSSOSecretsForViewer(t *testing.T) {
	h, st := newTestServerWithStore(t)
	adminCookie := bootstrapAdmin(t, h)

	const (
		clientSecret = "LEAKED_OIDC_CLIENT_SECRET_xyz"
		privateKey   = "LEAKED_SAML_PRIVATE_KEY_abc"
	)
	raw := `{
		"local_login_enabled": true,
		"default_role": "viewer",
		"oidc": {
			"enabled": true,
			"issuer": "https://idp.example.com",
			"client_id": "status-app",
			"client_secret": "` + clientSecret + `",
			"scopes": ["openid", "profile", "email"]
		},
		"saml": {
			"enabled": false,
			"sp_private_key_pem": "` + privateKey + `"
		}
	}`
	_, err := st.DB.ExecContext(context.Background(), `
		INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value
	`, auth.SSOConfigKey, raw)
	if err != nil {
		t.Fatalf("seed sso_config: %v", err)
	}

	// Create and login as viewer.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/users", bytes.NewBufferString(
		`{"username":"viewer1","password":"password123","role":"viewer"}`,
	))
	req.AddCookie(&http.Cookie{Name: "status_session", Value: adminCookie})
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create viewer: %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/login", bytes.NewBufferString(
		`{"username":"viewer1","password":"password123"}`,
	))
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("viewer login: %d %s", rec.Code, rec.Body.String())
	}
	viewerCookie := firstCookie(rec, "status_session")
	if viewerCookie == "" {
		t.Fatal("expected viewer session cookie")
	}

	assertSettingsOmitSecrets := func(t *testing.T, cookie string, role string) {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/settings", nil)
		req.AddCookie(&http.Cookie{Name: "status_session", Value: cookie})
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s GET /api/settings: %d %s", role, rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		if strings.Contains(body, auth.SSOConfigKey) {
			t.Fatalf("%s settings response includes %s key", role, auth.SSOConfigKey)
		}
		if strings.Contains(body, clientSecret) {
			t.Fatalf("%s settings response leaked OIDC client_secret", role)
		}
		if strings.Contains(body, privateKey) {
			t.Fatalf("%s settings response leaked SAML private key", role)
		}
		var settings map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &settings); err != nil {
			t.Fatalf("%s settings json: %v", role, err)
		}
		if _, ok := settings[auth.SSOConfigKey]; ok {
			t.Fatalf("%s settings map still has %s", role, auth.SSOConfigKey)
		}
		if settings["public_url"] == "" && settings["retention_days"] == "" {
			t.Fatalf("%s expected non-secret settings present, got %#v", role, settings)
		}
	}

	assertSettingsOmitSecrets(t, viewerCookie, "viewer")
	assertSettingsOmitSecrets(t, adminCookie, "admin")

	// Viewer must not reach the admin SSO config endpoint either.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/settings/sso", nil)
	req.AddCookie(&http.Cookie{Name: "status_session", Value: viewerCookie})
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("viewer GET /api/settings/sso: want 403, got %d %s", rec.Code, rec.Body.String())
	}

	// Admin SSO endpoint redacts secrets (does not return plaintext).
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/settings/sso", nil)
	req.AddCookie(&http.Cookie{Name: "status_session", Value: adminCookie})
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin GET /api/settings/sso: %d %s", rec.Code, rec.Body.String())
	}
	adminSSOBody := rec.Body.String()
	if strings.Contains(adminSSOBody, clientSecret) || strings.Contains(adminSSOBody, privateKey) {
		t.Fatalf("admin SSO response leaked plaintext secrets: %s", adminSSOBody)
	}
}
