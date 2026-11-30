package auth

import (
	"context"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"github.com/crewjam/saml"
	"github.com/omidfarhang/status-omid-dev/internal/models"
)

// SAMLManager builds and caches a SAML service provider from SSO config.
type SAMLManager struct {
	mu       sync.Mutex
	sp       *saml.ServiceProvider
	cacheKey string
}

// NewSAMLManager creates an empty SAML manager.
func NewSAMLManager() *SAMLManager {
	return &SAMLManager{}
}

// Invalidate clears the cached SP.
func (m *SAMLManager) Invalidate() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sp = nil
	m.cacheKey = ""
}

func (m *SAMLManager) getSP(ctx context.Context, cfg models.SSOConfig, publicURL string) (*saml.ServiceProvider, error) {
	if !cfg.SAML.Enabled {
		return nil, fmt.Errorf("SAML is not enabled")
	}
	key := cfg.SAML.SPEntityID + "|" + cfg.SAML.IDPMetadataURL + "|" + hashShort(cfg.SAML.IDPMetadataXML) + "|" + hashShort(cfg.SAML.SPCertificatePEM)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.sp != nil && m.cacheKey == key {
		return m.sp, nil
	}
	sp, err := buildServiceProvider(ctx, cfg, publicURL)
	if err != nil {
		return nil, err
	}
	m.sp = sp
	m.cacheKey = key
	return sp, nil
}

func hashShort(s string) string {
	if len(s) <= 32 {
		return s
	}
	return HashToken(s)[:16]
}

func buildServiceProvider(ctx context.Context, cfg models.SSOConfig, publicURL string) (*saml.ServiceProvider, error) {
	keyPair, err := tls.X509KeyPair([]byte(cfg.SAML.SPCertificatePEM), []byte(cfg.SAML.SPPrivateKeyPEM))
	if err != nil {
		return nil, fmt.Errorf("parse SP key pair: %w", err)
	}
	keyPair.Leaf, err = x509.ParseCertificate(keyPair.Certificate[0])
	if err != nil {
		return nil, fmt.Errorf("parse SP certificate: %w", err)
	}
	priv, ok := keyPair.PrivateKey.(*rsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("SP private key must be RSA")
	}

	idp, err := loadIDPMetadata(ctx, cfg)
	if err != nil {
		return nil, err
	}

	base := strings.TrimRight(publicURL, "/")
	metadataURL, err := url.Parse(base + "/api/auth/saml/metadata")
	if err != nil {
		return nil, fmt.Errorf("parse metadata url: %w", err)
	}
	acsURL, err := url.Parse(base + "/api/auth/saml/acs")
	if err != nil {
		return nil, fmt.Errorf("parse acs url: %w", err)
	}
	sloURL, err := url.Parse(base + "/api/auth/saml/slo")
	if err != nil {
		return nil, fmt.Errorf("parse slo url: %w", err)
	}

	entityID := cfg.SAML.SPEntityID
	if entityID == "" {
		entityID = metadataURL.String()
	}

	return &saml.ServiceProvider{
		EntityID:          entityID,
		Key:               priv,
		Certificate:       keyPair.Leaf,
		MetadataURL:       *metadataURL,
		AcsURL:            *acsURL,
		SloURL:            *sloURL,
		IDPMetadata:       idp,
		AuthnNameIDFormat: saml.EmailAddressNameIDFormat,
		AllowIDPInitiated: true,
	}, nil
}

func loadIDPMetadata(ctx context.Context, cfg models.SSOConfig) (*saml.EntityDescriptor, error) {
	var raw []byte
	if strings.TrimSpace(cfg.SAML.IDPMetadataXML) != "" {
		raw = []byte(cfg.SAML.IDPMetadataXML)
	} else if cfg.SAML.IDPMetadataURL != "" {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, cfg.SAML.IDPMetadataURL, nil)
		if err != nil {
			return nil, err
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return nil, fmt.Errorf("fetch IdP metadata: %w", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("fetch IdP metadata: status %d", resp.StatusCode)
		}
		raw, err = io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		if err != nil {
			return nil, err
		}
	} else {
		return nil, fmt.Errorf("SAML IdP metadata is required")
	}

	var entities saml.EntitiesDescriptor
	if err := xml.Unmarshal(raw, &entities); err == nil && len(entities.EntityDescriptors) > 0 {
		return &entities.EntityDescriptors[0], nil
	}
	var entity saml.EntityDescriptor
	if err := xml.Unmarshal(raw, &entity); err != nil {
		return nil, fmt.Errorf("parse IdP metadata: %w", err)
	}
	return &entity, nil
}

// MetadataXML returns the SP metadata document.
func (m *SAMLManager) MetadataXML(ctx context.Context, cfg models.SSOConfig, publicURL string) ([]byte, error) {
	sp, err := m.getSP(ctx, cfg, publicURL)
	if err != nil {
		return nil, err
	}
	return xml.MarshalIndent(sp.Metadata(), "", "  ")
}

// AuthRequest is a redirect to the IdP plus the AuthnRequest ID for ACS validation.
type AuthRequest struct {
	RedirectURL string
	RequestID   string
}

// MakeAuthRequest builds an SP-initiated login redirect.
func (m *SAMLManager) MakeAuthRequest(ctx context.Context, cfg models.SSOConfig, publicURL, relayState string) (*AuthRequest, error) {
	sp, err := m.getSP(ctx, cfg, publicURL)
	if err != nil {
		return nil, err
	}
	binding := saml.HTTPRedirectBinding
	authReq, err := sp.MakeAuthenticationRequest(sp.GetSSOBindingLocation(binding), binding, saml.HTTPPostBinding)
	if err != nil {
		return nil, err
	}
	redir, err := authReq.Redirect(relayState, sp)
	if err != nil {
		return nil, err
	}
	return &AuthRequest{RedirectURL: redir.String(), RequestID: authReq.ID}, nil
}

// ParseACS validates the assertion consumer response and returns identity claims.
func (m *SAMLManager) ParseACS(ctx context.Context, cfg models.SSOConfig, publicURL string, r *http.Request, possibleRequestIDs []string) (subject, email, displayName string, err error) {
	sp, err := m.getSP(ctx, cfg, publicURL)
	if err != nil {
		return "", "", "", err
	}
	if possibleRequestIDs == nil {
		possibleRequestIDs = []string{""}
	}
	assertion, err := sp.ParseResponse(r, possibleRequestIDs)
	if err != nil {
		return "", "", "", fmt.Errorf("parse SAML response: %w", err)
	}
	if assertion.Subject == nil || assertion.Subject.NameID == nil {
		return "", "", "", fmt.Errorf("SAML assertion missing NameID")
	}
	subject = assertion.Subject.NameID.Value
	email = subject
	displayName = ""
	for _, stmt := range assertion.AttributeStatements {
		for _, a := range stmt.Attributes {
			name := strings.ToLower(a.Name)
			friendly := strings.ToLower(a.FriendlyName)
			var val string
			if len(a.Values) > 0 {
				val = a.Values[0].Value
			}
			if val == "" {
				continue
			}
			switch {
			case strings.Contains(name, "email") || friendly == "mail" || friendly == "email":
				email = val
			case strings.Contains(name, "displayname") || strings.Contains(name, "cn") ||
				friendly == "displayname" || friendly == "cn":
				displayName = val
			}
		}
	}
	if displayName == "" {
		displayName = email
	}
	return subject, email, displayName, nil
}
