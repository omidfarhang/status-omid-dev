package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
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
	return cfg, nil
}

// SaveSSOConfig persists SSO settings. Generates a SAML SP keypair when enabling SAML without one.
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

	raw, err := json.Marshal(cfg)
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
