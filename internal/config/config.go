package config

import (
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/secretbox"
)

// Config holds process configuration loaded from the environment.
type Config struct {
	ListenAddr            string
	DatabaseURL           string // sqlite://path or postgres:// DSN
	DataDir               string
	PublicURL             string
	SessionTTL            time.Duration
	CookieSecure          bool
	CookieName            string
	RetentionDays         int
	DevCORSOrigins        []string
	AgentHealthChannelIDs []int64

	// SetupToken, when non-empty, must be supplied on POST /api/setup (first-admin bootstrap).
	SetupToken string

	// SecretsEncryptionKey is a 32-byte KEK for envelope-encrypting TOTP secrets,
	// agent token_secret, SSO (OIDC client_secret / SAML SP key), and alert
	// channel secrets (SMTP password / sensitive webhook headers) at rest.
	// Nil when SECRETS_ENCRYPTION_KEY is unset (plaintext storage; allowed only
	// for local http). Load fails closed when the key is empty and PUBLIC_URL
	// is https or PRODUCTION is true.
	SecretsEncryptionKey []byte

	// HAEnabled runs leader election + config fan-out (Postgres only).
	HAEnabled  bool
	InstanceID string

	// TrustedProxies is the CIDR allowlist of reverse proxies whose
	// X-Forwarded-* / X-Real-IP headers are honored (client IP, HSTS, host).
	// Empty means trust no forwarded headers (TCP peer only).
	TrustedProxies []netip.Prefix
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

	cookieSecureRaw := strings.TrimSpace(os.Getenv("COOKIE_SECURE"))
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
	if err := applyCookieSecureFailClosed(&cfg, cookieSecureRaw); err != nil {
		return Config{}, err
	}

	if raw := strings.TrimSpace(os.Getenv("SECRETS_ENCRYPTION_KEY")); raw != "" {
		key, err := secretbox.ParseKey(raw)
		if err != nil {
			return Config{}, fmt.Errorf("SECRETS_ENCRYPTION_KEY: %w", err)
		}
		cfg.SecretsEncryptionKey = key
	}
	if err := requireSecretsEncryptionKey(&cfg); err != nil {
		return Config{}, err
	}

	proxies, err := parseTrustedProxies(os.Getenv("TRUSTED_PROXIES"))
	if err != nil {
		return Config{}, fmt.Errorf("TRUSTED_PROXIES: %w", err)
	}
	cfg.TrustedProxies = proxies

	if raw := strings.TrimSpace(os.Getenv("STATUS_AGENT_HEALTH_CHANNEL_IDS")); raw != "" {
		for _, item := range strings.Split(raw, ",") {
			id, err := strconv.ParseInt(strings.TrimSpace(item), 10, 64)
			if err != nil || id <= 0 {
				return Config{}, fmt.Errorf("STATUS_AGENT_HEALTH_CHANNEL_IDS must contain comma-separated positive channel IDs")
			}
			cfg.AgentHealthChannelIDs = append(cfg.AgentHealthChannelIDs, id)
		}
	}

	return cfg, nil
}

// DefaultTrustedProxies is used when TRUSTED_PROXIES is unset. Covers loopback
// (host nginx → published port) and typical Docker/private networks so Compose
// + host nginx works without extra env. Set TRUSTED_PROXIES=none to trust no
// forwarded headers, or a tighter comma-separated CIDR list in production.
const DefaultTrustedProxies = "127.0.0.0/8,::1/128,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16"

// parseTrustedProxies parses TRUSTED_PROXIES. Unset/blank → DefaultTrustedProxies;
// "none" or "-" → empty (ignore all forwarded headers); otherwise comma-separated
// CIDRs or bare IPs (bare IPv4 → /32, bare IPv6 → /128).
func parseTrustedProxies(raw string) ([]netip.Prefix, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		raw = DefaultTrustedProxies
	}
	if strings.EqualFold(raw, "none") || raw == "-" {
		return nil, nil
	}
	var out []netip.Prefix
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		p, err := parseProxyPrefix(part)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no valid CIDRs (use comma-separated prefixes, or none to disable)")
	}
	return out, nil
}

func parseProxyPrefix(s string) (netip.Prefix, error) {
	if strings.Contains(s, "/") {
		p, err := netip.ParsePrefix(s)
		if err != nil {
			return netip.Prefix{}, fmt.Errorf("invalid CIDR %q: %w", s, err)
		}
		return p, nil
	}
	ip, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Prefix{}, fmt.Errorf("invalid IP/CIDR %q: %w", s, err)
	}
	bits := 32
	if ip.Is6() {
		bits = 128
	}
	return netip.PrefixFrom(ip, bits), nil
}

// SecretsBox returns an envelope Box for at-rest secrets (disabled when no key).
func (c Config) SecretsBox() *secretbox.Box {
	if len(c.SecretsEncryptionKey) == 0 {
		return &secretbox.Box{}
	}
	b, err := secretbox.New(c.SecretsEncryptionKey)
	if err != nil {
		// Load() already validated the key; treat as disabled rather than panic.
		return &secretbox.Box{}
	}
	return b
}

// applyCookieSecureFailClosed forces Secure session cookies when PUBLIC_URL is https.
// Explicit COOKIE_SECURE=false with an https PUBLIC_URL is rejected so misconfigured
// bare deploys cannot start with cookies that would leak on plain HTTP.
func applyCookieSecureFailClosed(cfg *Config, cookieSecureRaw string) error {
	u, err := url.Parse(cfg.PublicURL)
	if err != nil || u.Scheme == "" {
		return nil
	}
	if !strings.EqualFold(u.Scheme, "https") {
		return nil
	}
	if cookieSecureRaw != "" && !cfg.CookieSecure {
		return fmt.Errorf("COOKIE_SECURE cannot be false when PUBLIC_URL uses https (got COOKIE_SECURE=%q)", cookieSecureRaw)
	}
	cfg.CookieSecure = true
	return nil
}

// requireSecretsEncryptionKey refuses to start without a KEK when the deploy looks
// production-like (https PUBLIC_URL or explicit PRODUCTION=true). Local http
// defaults may still run with plaintext secrets.
func requireSecretsEncryptionKey(cfg *Config) error {
	if len(cfg.SecretsEncryptionKey) > 0 {
		return nil
	}
	if !isProductionLike(cfg) {
		return nil
	}
	return fmt.Errorf("SECRETS_ENCRYPTION_KEY is required when PUBLIC_URL uses https or PRODUCTION is true (generate with: openssl rand -base64 32)")
}

// isProductionLike reports whether env suggests a production-style deploy.
func isProductionLike(cfg *Config) bool {
	if envTruthy("PRODUCTION") {
		return true
	}
	u, err := url.Parse(cfg.PublicURL)
	if err != nil || u.Scheme == "" {
		return false
	}
	return strings.EqualFold(u.Scheme, "https")
}

func envTruthy(key string) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	return v == "1" || v == "true" || v == "yes"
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
