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
	"github.com/omidfarhang/status-omid-dev/internal/config"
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
		`{"username":"viewer1","password":"password1234","role":"viewer"}`,
	))
	addSession(req, adminCookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create viewer: %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/login", bytes.NewBufferString(
		`{"username":"viewer1","password":"password1234"}`,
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
		addSession(req, cookie)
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
	addSession(req, viewerCookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("viewer GET /api/settings/sso: want 403, got %d %s", rec.Code, rec.Body.String())
	}

	// Admin SSO endpoint redacts secrets (does not return plaintext).
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/settings/sso", nil)
	addSession(req, adminCookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin GET /api/settings/sso: %d %s", rec.Code, rec.Body.String())
	}
	adminSSOBody := rec.Body.String()
	if strings.Contains(adminSSOBody, clientSecret) || strings.Contains(adminSSOBody, privateKey) {
		t.Fatalf("admin SSO response leaked plaintext secrets: %s", adminSSOBody)
	}
}

func TestPatchSettingsRejectsInvalidPublicURL(t *testing.T) {
	h := newTestServer(t)
	cookie := bootstrapAdmin(t, h)

	for _, bad := range []string{"not-a-url", "ftp://example.com", "//example.com", "https://"} {
		body := bytes.NewBufferString(`{"public_url":` + jsonString(bad) + `}`)
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPatch, "/api/settings", body)
		addSession(req, cookie)
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("public_url %q: want 400, got %d %s", bad, rec.Code, rec.Body.String())
		}
	}

	// Empty is allowed (falls back to PUBLIC_URL env).
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, "/api/settings", bytes.NewBufferString(`{"public_url":""}`))
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("empty public_url: want 200, got %d %s", rec.Code, rec.Body.String())
	}
}

func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func TestSSOPublicURLPrefersSettingsOverEnv(t *testing.T) {
	h, st := newTestServerWithCfg(t, config.Config{PublicURL: "http://env.example:8080"})
	cookie := bootstrapAdmin(t, h)

	// With no DB setting, SAML SP entity ID should use env PUBLIC_URL.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/settings/sso", bytes.NewBufferString(`{
		"local_login_enabled": true,
		"default_role": "viewer",
		"oidc": {"enabled": false},
		"saml": {
			"enabled": true,
			"idp_metadata_url": "https://idp.example/metadata",
			"sp_entity_id": ""
		}
	}`))
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("put sso (env): %d %s", rec.Code, rec.Body.String())
	}
	var sso map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &sso); err != nil {
		t.Fatalf("sso json: %v", err)
	}
	saml, _ := sso["saml"].(map[string]any)
	entity, _ := saml["sp_entity_id"].(string)
	if entity != "http://env.example:8080/api/auth/saml/metadata" {
		t.Fatalf("env fallback entity = %q", entity)
	}

	// Settings public_url wins over env.
	_, err := st.DB.ExecContext(context.Background(), `
		INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value
	`, "public_url", "https://settings.example")
	if err != nil {
		t.Fatalf("seed public_url: %v", err)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/api/settings/sso", bytes.NewBufferString(`{
		"local_login_enabled": true,
		"default_role": "viewer",
		"oidc": {"enabled": false},
		"saml": {
			"enabled": true,
			"idp_metadata_url": "https://idp.example/metadata",
			"sp_entity_id": ""
		}
	}`))
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("put sso (db): %d %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &sso); err != nil {
		t.Fatalf("sso json: %v", err)
	}
	saml, _ = sso["saml"].(map[string]any)
	entity, _ = saml["sp_entity_id"].(string)
	if entity != "https://settings.example/api/auth/saml/metadata" {
		t.Fatalf("db override entity = %q", entity)
	}
}
