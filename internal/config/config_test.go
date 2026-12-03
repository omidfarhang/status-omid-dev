package config_test

import (
	"testing"

	"github.com/omidfarhang/status-omid-dev/internal/config"
)

func TestLoad_HARequiresPostgres(t *testing.T) {
	t.Setenv("HA_ENABLED", "true")
	t.Setenv("DATABASE_URL", "sqlite:///tmp/x.db")
	t.Setenv("DATA_DIR", t.TempDir())
	if _, err := config.Load(); err == nil {
		t.Fatal("expected error when HA_ENABLED with sqlite URL")
	}
}

func TestLoad_HAWithPostgresOK(t *testing.T) {
	t.Setenv("HA_ENABLED", "true")
	t.Setenv("DATABASE_URL", "postgres://status:x@localhost:5432/status?sslmode=disable")
	t.Setenv("INSTANCE_ID", "node-1")
	t.Setenv("DATA_DIR", t.TempDir())
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.HAEnabled || cfg.InstanceID != "node-1" {
		t.Fatalf("cfg = %+v", cfg)
	}
}

func TestLoad_Defaults(t *testing.T) {
	t.Setenv("HA_ENABLED", "")
	t.Setenv("DATABASE_URL", "")
	t.Setenv("INSTANCE_ID", "")
	t.Setenv("SETUP_TOKEN", "")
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
}

func TestLoad_SetupToken(t *testing.T) {
	t.Setenv("SETUP_TOKEN", "  secret-setup  ")
	t.Setenv("DATA_DIR", t.TempDir())
	t.Setenv("DATABASE_URL", "")
	t.Setenv("HA_ENABLED", "")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SetupToken != "secret-setup" {
		t.Fatalf("SetupToken = %q", cfg.SetupToken)
	}
}
