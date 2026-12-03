package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds process configuration loaded from the environment.
type Config struct {
	ListenAddr     string
	DatabaseURL    string // sqlite://path or postgres:// DSN
	DataDir        string
	PublicURL      string
	SessionTTL     time.Duration
	CookieSecure   bool
	CookieName     string
	RetentionDays  int
	DevCORSOrigins []string

	// SetupToken, when non-empty, must be supplied on POST /api/setup (first-admin bootstrap).
	SetupToken string

	// HAEnabled runs leader election + config fan-out (Postgres only).
	HAEnabled  bool
	InstanceID string
}

// Load reads configuration from environment variables with sensible defaults.
func Load() (Config, error) {
	cfg := Config{
		ListenAddr:    envOr("LISTEN_ADDR", ":8080"),
		DataDir:       envOr("DATA_DIR", "./data"),
		PublicURL:     envOr("PUBLIC_URL", "http://localhost:8080"),
		CookieName:    envOr("SESSION_COOKIE", "status_session"),
		RetentionDays: envInt("RETENTION_DAYS", 30),
		SessionTTL:    time.Duration(envInt("SESSION_TTL_HOURS", 24*7)) * time.Hour,
		InstanceID:    strings.TrimSpace(os.Getenv("INSTANCE_ID")),
		SetupToken:    strings.TrimSpace(os.Getenv("SETUP_TOKEN")),
	}

	cfg.DatabaseURL = envOr("DATABASE_URL", "")
	if cfg.DatabaseURL == "" {
		cfg.DatabaseURL = "sqlite://" + strings.TrimRight(cfg.DataDir, "/") + "/status.db"
	}

	secure := strings.ToLower(envOr("COOKIE_SECURE", "false"))
	cfg.CookieSecure = secure == "1" || secure == "true" || secure == "yes"

	ha := strings.ToLower(envOr("HA_ENABLED", "false"))
	cfg.HAEnabled = ha == "1" || ha == "true" || ha == "yes"

	if origins := strings.TrimSpace(os.Getenv("DEV_CORS_ORIGINS")); origins != "" {
		for _, o := range strings.Split(origins, ",") {
			o = strings.TrimSpace(o)
			if o != "" {
				cfg.DevCORSOrigins = append(cfg.DevCORSOrigins, o)
			}
		}
	}

	if cfg.ListenAddr == "" {
		return Config{}, fmt.Errorf("LISTEN_ADDR must not be empty")
	}
	if cfg.HAEnabled {
		lower := strings.ToLower(cfg.DatabaseURL)
		if !strings.HasPrefix(lower, "postgres://") && !strings.HasPrefix(lower, "postgresql://") {
			return Config{}, fmt.Errorf("HA_ENABLED requires Postgres DATABASE_URL (SQLite is unsupported in HA mode)")
		}
	}
	return cfg, nil
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}
