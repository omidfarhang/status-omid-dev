package config_test

import (
	"encoding/base64"
	"testing"

	"github.com/omidfarhang/status-omid-dev/internal/config"
)

func TestLoad_HARequiresPostgres(t *testing.T) {
	t.Setenv("HA_ENABLED", "true")
	t.Setenv("DATABASE_URL", "sqlite:///tmp/x.db")
	t.Setenv("PRODUCTION", "")
	t.Setenv("PUBLIC_URL", "http://localhost:8080")
	t.Setenv("SECRETS_ENCRYPTION_KEY", "")
	t.Setenv("DATA_DIR", t.TempDir())
	if _, err := config.Load(); err == nil {
		t.Fatal("expected error when HA_ENABLED with sqlite URL")
	}
}

func TestLoad_HAWithPostgresOK(t *testing.T) {
	t.Setenv("HA_ENABLED", "true")
	t.Setenv("DATABASE_URL", "postgres://status:x@localhost:5432/status?sslmode=disable")
	t.Setenv("INSTANCE_ID", "node-1")
	t.Setenv("PRODUCTION", "")
	t.Setenv("PUBLIC_URL", "http://localhost:8080")
	t.Setenv("SECRETS_ENCRYPTION_KEY", "")
	t.Setenv("DATA_DIR", t.TempDir())
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.HAEnabled || cfg.InstanceID != "node-1" {
		t.Fatalf("cfg = %+v", cfg)
	}
}

func testKeyB64() string {
	return base64.StdEncoding.EncodeToString(make([]byte, 32))
}

func TestLoad_Defaults(t *testing.T) {
	t.Setenv("HA_ENABLED", "")
	t.Setenv("DATABASE_URL", "")
	t.Setenv("INSTANCE_ID", "")
	t.Setenv("SETUP_TOKEN", "")
	t.Setenv("SECRETS_ENCRYPTION_KEY", "")
	t.Setenv("PRODUCTION", "")
	t.Setenv("PUBLIC_URL", "")
	t.Setenv("COOKIE_SECURE", "")
	dir := t.TempDir()
	t.Setenv("DATA_DIR", dir)
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HAEnabled {
		t.Fatal("HA should be off by default")
	}
	if cfg.SetupToken != "" {
		t.Fatalf("SetupToken = %q, want empty", cfg.SetupToken)
	}
	if len(cfg.SecretsEncryptionKey) != 0 {
		t.Fatal("SecretsEncryptionKey should be empty by default")
	}
	if cfg.CookieSecure {
		t.Fatal("CookieSecure should be off by default for http PUBLIC_URL")
	}
}

func TestLoad_CookieSecureForcedForHTTPSPublicURL(t *testing.T) {
	t.Setenv("DATA_DIR", t.TempDir())
	t.Setenv("DATABASE_URL", "")
	t.Setenv("HA_ENABLED", "")
	t.Setenv("PRODUCTION", "")
	t.Setenv("PUBLIC_URL", "https://status.example.com")
	t.Setenv("COOKIE_SECURE", "")
	t.Setenv("SECRETS_ENCRYPTION_KEY", testKeyB64())
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.CookieSecure {
		t.Fatal("CookieSecure should be forced true when PUBLIC_URL is https")
	}
}

func TestLoad_CookieSecureFalseRejectedForHTTPS(t *testing.T) {
	t.Setenv("DATA_DIR", t.TempDir())
	t.Setenv("DATABASE_URL", "")
	t.Setenv("HA_ENABLED", "")
	t.Setenv("PRODUCTION", "")
	t.Setenv("PUBLIC_URL", "https://status.example.com")
	t.Setenv("COOKIE_SECURE", "false")
	t.Setenv("SECRETS_ENCRYPTION_KEY", testKeyB64())
	if _, err := config.Load(); err == nil {
		t.Fatal("expected error when COOKIE_SECURE=false with https PUBLIC_URL")
	}
}

func TestLoad_CookieSecureHTTPAllowsFalse(t *testing.T) {
	t.Setenv("DATA_DIR", t.TempDir())
	t.Setenv("DATABASE_URL", "")
	t.Setenv("HA_ENABLED", "")
	t.Setenv("PRODUCTION", "")
	t.Setenv("PUBLIC_URL", "http://localhost:8080")
	t.Setenv("COOKIE_SECURE", "false")
	t.Setenv("SECRETS_ENCRYPTION_KEY", "")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.CookieSecure {
		t.Fatal("CookieSecure should remain false for http PUBLIC_URL")
	}
}

func TestLoad_SetupToken(t *testing.T) {
	t.Setenv("SETUP_TOKEN", "  secret-setup  ")
	t.Setenv("DATA_DIR", t.TempDir())
	t.Setenv("DATABASE_URL", "")
	t.Setenv("HA_ENABLED", "")
	t.Setenv("PRODUCTION", "")
	t.Setenv("PUBLIC_URL", "http://localhost:8080")
	t.Setenv("SECRETS_ENCRYPTION_KEY", "")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SetupToken != "secret-setup" {
		t.Fatalf("SetupToken = %q", cfg.SetupToken)
	}
}

func TestLoad_SecretsEncryptionKey(t *testing.T) {
	t.Setenv("DATA_DIR", t.TempDir())
	t.Setenv("DATABASE_URL", "")
	t.Setenv("HA_ENABLED", "")
	t.Setenv("PRODUCTION", "")
	t.Setenv("PUBLIC_URL", "http://localhost:8080")
	t.Setenv("COOKIE_SECURE", "")
	keyB64 := testKeyB64()
	t.Setenv("SECRETS_ENCRYPTION_KEY", keyB64)
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.SecretsEncryptionKey) != 32 {
		t.Fatalf("key len = %d", len(cfg.SecretsEncryptionKey))
	}
	if !cfg.SecretsBox().Enabled() {
		t.Fatal("expected secrets box enabled")
	}

	t.Setenv("SECRETS_ENCRYPTION_KEY", "not-a-valid-key")
	if _, err := config.Load(); err == nil {
		t.Fatal("expected invalid key error")
	}
}

func TestLoad_SecretsEncryptionKeyRequiredForHTTPS(t *testing.T) {
	t.Setenv("DATA_DIR", t.TempDir())
	t.Setenv("DATABASE_URL", "")
	t.Setenv("HA_ENABLED", "")
	t.Setenv("PRODUCTION", "")
	t.Setenv("PUBLIC_URL", "https://status.example.com")
	t.Setenv("COOKIE_SECURE", "")
	t.Setenv("SECRETS_ENCRYPTION_KEY", "")
	if _, err := config.Load(); err == nil {
		t.Fatal("expected error when SECRETS_ENCRYPTION_KEY empty with https PUBLIC_URL")
	}
}

func TestLoad_SecretsEncryptionKeyRequiredForPRODUCTION(t *testing.T) {
	t.Setenv("DATA_DIR", t.TempDir())
	t.Setenv("DATABASE_URL", "")
	t.Setenv("HA_ENABLED", "")
	t.Setenv("PRODUCTION", "true")
	t.Setenv("PUBLIC_URL", "http://localhost:8080")
	t.Setenv("COOKIE_SECURE", "")
	t.Setenv("SECRETS_ENCRYPTION_KEY", "")
	if _, err := config.Load(); err == nil {
		t.Fatal("expected error when SECRETS_ENCRYPTION_KEY empty with PRODUCTION=true")
	}

	t.Setenv("SECRETS_ENCRYPTION_KEY", testKeyB64())
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.SecretsEncryptionKey) != 32 {
		t.Fatalf("key len = %d", len(cfg.SecretsEncryptionKey))
	}
}
