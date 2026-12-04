package auth_test

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/auth"
	"github.com/omidfarhang/status-omid-dev/internal/db"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/secretbox"
)

func TestSSOSecretsEncryptedAtRest(t *testing.T) {
	ctx := context.Background()
	sqlDB, err := db.Open("sqlite://" + filepath.Join(t.TempDir(), "sso-enc.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	kek := make([]byte, 32)
	if _, err := rand.Read(kek); err != nil {
		t.Fatal(err)
	}
	box, err := secretbox.New(kek)
	if err != nil {
		t.Fatal(err)
	}
	st := &auth.Store{DB: sqlDB, SessionTTL: time.Hour, Secrets: box}

	saved, err := st.SaveSSOConfig(ctx, models.SSOConfig{
		LocalLoginEnabled: true,
		DefaultRole:       models.RoleViewer,
		OIDC: models.OIDCConfig{
			Enabled:      true,
			Issuer:       "https://idp.example/realms/app",
			ClientID:     "status",
			ClientSecret: "oidc-super-secret",
			Scopes:       []string{"openid", "email"},
		},
		SAML: models.SAMLConfig{
			Enabled:        true,
			IDPMetadataURL: "https://idp.example/metadata",
		},
	}, "https://status.example")
	if err != nil {
		t.Fatal(err)
	}
	if saved.OIDC.ClientSecret != "oidc-super-secret" {
		t.Fatalf("SaveSSOConfig should return plaintext secret, got %q", saved.OIDC.ClientSecret)
	}
	if saved.SAML.SPPrivateKeyPEM == "" || !strings.Contains(saved.SAML.SPPrivateKeyPEM, "PRIVATE KEY") {
		t.Fatal("expected generated SP private key in return value")
	}

	var raw string
	if err := sqlDB.QueryRow(`SELECT value FROM settings WHERE key = ?`, auth.SSOConfigKey).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var stored models.SSOConfig
	if err := json.Unmarshal([]byte(raw), &stored); err != nil {
		t.Fatal(err)
	}
	if !secretbox.IsSealed(stored.OIDC.ClientSecret) {
		t.Fatalf("expected sealed client_secret, got %q", stored.OIDC.ClientSecret)
	}
	if strings.Contains(raw, "oidc-super-secret") {
		t.Fatal("plaintext OIDC client_secret present in settings row")
	}
	if !secretbox.IsSealed(stored.SAML.SPPrivateKeyPEM) {
		t.Fatalf("expected sealed SP private key, got %q", stored.SAML.SPPrivateKeyPEM[:min(40, len(stored.SAML.SPPrivateKeyPEM))])
	}
	if strings.Contains(raw, "BEGIN RSA PRIVATE KEY") {
		t.Fatal("plaintext SAML private key present in settings row")
	}

	loaded, err := st.GetSSOConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.OIDC.ClientSecret != "oidc-super-secret" {
		t.Fatalf("GetSSOConfig client_secret=%q", loaded.OIDC.ClientSecret)
	}
	if loaded.SAML.SPPrivateKeyPEM != saved.SAML.SPPrivateKeyPEM {
		t.Fatal("GetSSOConfig SP private key mismatch")
	}
}

func TestReencryptSSOSecrets(t *testing.T) {
	ctx := context.Background()
	sqlDB, err := db.Open("sqlite://" + filepath.Join(t.TempDir(), "sso-migrate.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	plain := &auth.Store{DB: sqlDB, SessionTTL: time.Hour}
	_, err = plain.SaveSSOConfig(ctx, models.SSOConfig{
		LocalLoginEnabled: true,
		DefaultRole:       models.RoleViewer,
		OIDC: models.OIDCConfig{
			Enabled:      true,
			Issuer:       "https://idp.example",
			ClientID:     "status",
			ClientSecret: "legacy-secret",
		},
	}, "https://status.example")
	if err != nil {
		t.Fatal(err)
	}
	var before string
	if err := sqlDB.QueryRow(`SELECT value FROM settings WHERE key = ?`, auth.SSOConfigKey).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(before, "legacy-secret") {
		t.Fatal("expected plaintext secret before migration")
	}

	kek := make([]byte, 32)
	_, _ = rand.Read(kek)
	box, _ := secretbox.New(kek)
	enc := &auth.Store{DB: sqlDB, SessionTTL: time.Hour, Secrets: box}
	n, err := enc.ReencryptSSOSecrets(ctx)
	if err != nil || n != 1 {
		t.Fatalf("reencrypt n=%d err=%v", n, err)
	}
	var after string
	if err := sqlDB.QueryRow(`SELECT value FROM settings WHERE key = ?`, auth.SSOConfigKey).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(after, "legacy-secret") {
		t.Fatal("plaintext still present after reencrypt")
	}
	loaded, err := enc.GetSSOConfig(ctx)
	if err != nil || loaded.OIDC.ClientSecret != "legacy-secret" {
		t.Fatalf("after migrate secret=%q err=%v", loaded.OIDC.ClientSecret, err)
	}
	n, err = enc.ReencryptSSOSecrets(ctx)
	if err != nil || n != 0 {
		t.Fatalf("second pass n=%d err=%v", n, err)
	}
}
