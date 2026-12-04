package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"database/sql"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/secretbox"
)

const SSOConfigKey = "sso_config"

// DefaultSSOConfig returns SSO defaults (local login on; providers off).
func DefaultSSOConfig() models.SSOConfig {
	return models.SSOConfig{
		LocalLoginEnabled: true,
		DefaultRole:       models.RoleViewer,
		OIDC: models.OIDCConfig{
			Enabled: false,
			Scopes:  []string{"openid", "profile", "email"},
		},
		SAML: models.SAMLConfig{
			Enabled: false,
		},
	}
}

// GetSSOConfig loads SSO settings from the settings table.
// OIDC client_secret and SAML SP private key are opened when sealed at rest.
func (s *Store) GetSSOConfig(ctx context.Context) (models.SSOConfig, error) {
	cfg := DefaultSSOConfig()
	var raw string
	err := s.DB.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, SSOConfigKey).Scan(&raw)
	if err != nil {
		return cfg, nil // defaults when unset
	}
	if strings.TrimSpace(raw) == "" {
		return cfg, nil
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return DefaultSSOConfig(), fmt.Errorf("parse sso_config: %w", err)
	}
	if cfg.DefaultRole == "" {
		cfg.DefaultRole = models.RoleViewer
	}
	if len(cfg.OIDC.Scopes) == 0 {
		cfg.OIDC.Scopes = []string{"openid", "profile", "email"}
	}
	cfg, err = s.openSSOSecrets(cfg)
	if err != nil {
		return DefaultSSOConfig(), err
	}
	return cfg, nil
}

// SaveSSOConfig persists SSO settings. Generates a SAML SP keypair when enabling SAML without one.
// OIDC client_secret and SAML SP private key are envelope-encrypted when a KEK is configured.
func (s *Store) SaveSSOConfig(ctx context.Context, cfg models.SSOConfig, publicURL string) (models.SSOConfig, error) {
	if cfg.DefaultRole != models.RoleAdmin && cfg.DefaultRole != models.RoleViewer {
		cfg.DefaultRole = models.RoleViewer
	}
	if len(cfg.OIDC.Scopes) == 0 {
		cfg.OIDC.Scopes = []string{"openid", "profile", "email"}
	}
	cfg.OIDC.Issuer = strings.TrimSpace(cfg.OIDC.Issuer)
	cfg.OIDC.ClientID = strings.TrimSpace(cfg.OIDC.ClientID)
	cfg.OIDC.ClientSecret = strings.TrimSpace(cfg.OIDC.ClientSecret)
	cfg.SAML.IDPMetadataURL = strings.TrimSpace(cfg.SAML.IDPMetadataURL)
	cfg.SAML.IDPMetadataXML = strings.TrimSpace(cfg.SAML.IDPMetadataXML)
	cfg.SAML.SPEntityID = strings.TrimSpace(cfg.SAML.SPEntityID)

	if cfg.OIDC.Enabled {
		if cfg.OIDC.Issuer == "" || cfg.OIDC.ClientID == "" || cfg.OIDC.ClientSecret == "" {
			return cfg, fmt.Errorf("OIDC requires issuer, client_id, and client_secret")
		}
	}
	if cfg.SAML.Enabled {
		if cfg.SAML.IDPMetadataURL == "" && cfg.SAML.IDPMetadataXML == "" {
			return cfg, fmt.Errorf("SAML requires idp_metadata_url or idp_metadata_xml")
		}
		if cfg.SAML.SPEntityID == "" {
			base := strings.TrimRight(publicURL, "/")
			cfg.SAML.SPEntityID = base + "/api/auth/saml/metadata"
		}
		if cfg.SAML.SPCertificatePEM == "" || cfg.SAML.SPPrivateKeyPEM == "" {
			certPEM, keyPEM, err := generateSPKeyPair(cfg.SAML.SPEntityID)
			if err != nil {
				return cfg, err
			}
			cfg.SAML.SPCertificatePEM = certPEM
			cfg.SAML.SPPrivateKeyPEM = keyPEM
		}
	}

	if !cfg.LocalLoginEnabled && !cfg.OIDC.Enabled && !cfg.SAML.Enabled {
		return cfg, fmt.Errorf("at least one login method must be enabled")
	}

	toStore, err := s.sealSSOSecrets(cfg)
	if err != nil {
		return cfg, err
	}
	raw, err := json.Marshal(toStore)
	if err != nil {
		return cfg, err
	}
	_, err = s.DB.ExecContext(ctx, `
		INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value
	`, SSOConfigKey, string(raw))
	if err != nil {
		return cfg, err
	}
	return cfg, nil
}

// ReencryptSSOSecrets seals plaintext OIDC client_secret / SAML SP private key when a KEK is set.
// Safe to call on every startup; returns 1 if the settings row was rewritten, else 0.
func (s *Store) ReencryptSSOSecrets(ctx context.Context) (int, error) {
	box := s.secretsBox()
	if !box.Enabled() {
		return 0, nil
	}
	var raw string
	err := s.DB.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, SSOConfigKey).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if strings.TrimSpace(raw) == "" {
		return 0, nil
	}
	var cfg models.SSOConfig
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return 0, fmt.Errorf("parse sso_config: %w", err)
	}
	changed := false
	if cfg.OIDC.ClientSecret != "" && !secretbox.IsSealed(cfg.OIDC.ClientSecret) {
		sealed, err := box.Seal(cfg.OIDC.ClientSecret)
		if err != nil {
			return 0, err
		}
		cfg.OIDC.ClientSecret = sealed
		changed = true
	}
	if cfg.SAML.SPPrivateKeyPEM != "" && !secretbox.IsSealed(cfg.SAML.SPPrivateKeyPEM) {
		sealed, err := box.Seal(cfg.SAML.SPPrivateKeyPEM)
		if err != nil {
			return 0, err
		}
		cfg.SAML.SPPrivateKeyPEM = sealed
		changed = true
	}
	if !changed {
		return 0, nil
	}
	out, err := json.Marshal(cfg)
	if err != nil {
		return 0, err
	}
	res, err := s.DB.ExecContext(ctx, `
		UPDATE settings SET value = ? WHERE key = ? AND value = ?
	`, string(out), SSOConfigKey, raw)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

func (s *Store) sealSSOSecrets(cfg models.SSOConfig) (models.SSOConfig, error) {
	out := cfg
	sealed, err := sealSecretField(s.secretsBox(), out.OIDC.ClientSecret)
	if err != nil {
		return out, err
	}
	out.OIDC.ClientSecret = sealed
	sealed, err = sealSecretField(s.secretsBox(), out.SAML.SPPrivateKeyPEM)
	if err != nil {
		return out, err
	}
	out.SAML.SPPrivateKeyPEM = sealed
	return out, nil
}

func (s *Store) openSSOSecrets(cfg models.SSOConfig) (models.SSOConfig, error) {
	out := cfg
	plain, err := s.secretsBox().Open(out.OIDC.ClientSecret)
	if err != nil {
		return out, err
	}
	out.OIDC.ClientSecret = plain
	plain, err = s.secretsBox().Open(out.SAML.SPPrivateKeyPEM)
	if err != nil {
		return out, err
	}
	out.SAML.SPPrivateKeyPEM = plain
	return out, nil
}

func sealSecretField(box *secretbox.Box, value string) (string, error) {
	if value == "" || secretbox.IsSealed(value) {
		return value, nil
	}
	return box.Seal(value)
}

// PublicSSOStatus returns unauthenticated login options (no secrets).
func (s *Store) PublicSSOStatus(ctx context.Context) (models.SSOPublicStatus, error) {
	cfg, err := s.GetSSOConfig(ctx)
	if err != nil {
		return models.SSOPublicStatus{}, err
	}
	return models.SSOPublicStatus{
		LocalLoginEnabled: cfg.LocalLoginEnabled,
		OIDCEnabled:       cfg.OIDC.Enabled,
		SAMLEnabled:       cfg.SAML.Enabled,
		DefaultRole:       cfg.DefaultRole,
	}, nil
}

// RedactSSOConfig clears secrets for API responses (keeps whether secret is set).
func RedactSSOConfig(cfg models.SSOConfig) models.SSOConfig {
	out := cfg
	if out.OIDC.ClientSecret != "" {
		out.OIDC.ClientSecret = "********"
	}
	if out.SAML.SPPrivateKeyPEM != "" {
		out.SAML.SPPrivateKeyPEM = "********"
	}
	return out
}

// MergeSSOConfig applies a patch over the existing config, preserving secrets when blank/redacted.
func MergeSSOConfig(existing, patch models.SSOConfig) models.SSOConfig {
	out := patch
	if out.OIDC.ClientSecret == "" || out.OIDC.ClientSecret == "********" {
		out.OIDC.ClientSecret = existing.OIDC.ClientSecret
	}
	if out.SAML.SPPrivateKeyPEM == "" || out.SAML.SPPrivateKeyPEM == "********" {
		out.SAML.SPPrivateKeyPEM = existing.SAML.SPPrivateKeyPEM
	}
	if out.SAML.SPCertificatePEM == "" {
		out.SAML.SPCertificatePEM = existing.SAML.SPCertificatePEM
	}
	return out
}

func generateSPKeyPair(commonName string) (certPEM, keyPEM string, err error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return "", "", err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return "", "", err
	}
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: commonName},
		NotBefore:    time.Now().UTC().Add(-time.Hour),
		NotAfter:     time.Now().UTC().Add(10 * 365 * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return "", "", err
	}
	certPEM = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	keyPEM = string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}))
	return certPEM, keyPEM, nil
}
