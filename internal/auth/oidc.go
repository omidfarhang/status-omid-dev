package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"golang.org/x/oauth2"
)

// OIDCIdentity is the verified identity from an OIDC ID token.
type OIDCIdentity struct {
	Subject           string
	Email             string
	EmailVerified     bool
	Name              string
	PreferredUsername string
}

// OIDCManager caches the provider and persists pending login states in the DB.
type OIDCManager struct {
	mu       sync.Mutex
	provider *oidc.Provider
	issuer   string
	store    *Store
}

// NewOIDCManager creates an OIDC manager that stores login state in store.
func NewOIDCManager(store *Store) *OIDCManager {
	return &OIDCManager{store: store}
}

func (m *OIDCManager) getProvider(ctx context.Context, issuer string) (*oidc.Provider, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.provider != nil && m.issuer == issuer {
		return m.provider, nil
	}
	p, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		return nil, fmt.Errorf("oidc discovery: %w", err)
	}
	m.provider = p
	m.issuer = issuer
	return p, nil
}

// Invalidate clears the cached provider (call after config change).
func (m *OIDCManager) Invalidate() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.provider = nil
	m.issuer = ""
}

func (m *OIDCManager) oauthConfig(cfg models.SSOConfig, redirectURL string, provider *oidc.Provider) *oauth2.Config {
	scopes := cfg.OIDC.Scopes
	if len(scopes) == 0 {
		scopes = []string{oidc.ScopeOpenID, "profile", "email"}
	}
	return &oauth2.Config{
		ClientID:     cfg.OIDC.ClientID,
		ClientSecret: cfg.OIDC.ClientSecret,
		RedirectURL:  redirectURL,
		Endpoint:     provider.Endpoint(),
		Scopes:       scopes,
	}
}

// BeginLogin returns the IdP auth URL and stores state/nonce in the shared DB.
func (m *OIDCManager) BeginLogin(ctx context.Context, cfg models.SSOConfig, redirectURL string) (authURL string, err error) {
	if !cfg.OIDC.Enabled {
		return "", fmt.Errorf("OIDC is not enabled")
	}
	if m.store == nil {
		return "", fmt.Errorf("OIDC state store is not configured")
	}
	provider, err := m.getProvider(ctx, cfg.OIDC.Issuer)
	if err != nil {
		return "", err
	}
	state, err := randomToken(16)
	if err != nil {
		return "", err
	}
	nonce, err := randomToken(16)
	if err != nil {
		return "", err
	}
	expires := time.Now().UTC().Add(oidcLoginStateTTL)
	if err := m.store.PutOIDCLoginState(ctx, state, nonce, expires); err != nil {
		return "", fmt.Errorf("store oidc state: %w", err)
	}

	oc := m.oauthConfig(cfg, redirectURL, provider)
	return oc.AuthCodeURL(state, oidc.Nonce(nonce)), nil
}

// CompleteLogin exchanges the code, verifies the ID token, and returns identity claims.
func (m *OIDCManager) CompleteLogin(ctx context.Context, cfg models.SSOConfig, redirectURL, code, state string) (OIDCIdentity, error) {
	var empty OIDCIdentity
	if !cfg.OIDC.Enabled {
		return empty, fmt.Errorf("OIDC is not enabled")
	}
	if m.store == nil {
		return empty, fmt.Errorf("OIDC state store is not configured")
	}
	nonce, err := m.store.ConsumeOIDCLoginState(ctx, state)
	if err != nil {
		return empty, fmt.Errorf("invalid or expired OIDC state")
	}

	provider, err := m.getProvider(ctx, cfg.OIDC.Issuer)
	if err != nil {
		return empty, err
	}
	oc := m.oauthConfig(cfg, redirectURL, provider)
	token, err := oc.Exchange(ctx, code)
	if err != nil {
		return empty, fmt.Errorf("token exchange: %w", err)
	}
	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok || rawIDToken == "" {
		return empty, fmt.Errorf("id_token missing from token response")
	}
	verifier := provider.Verifier(&oidc.Config{ClientID: cfg.OIDC.ClientID})
	idToken, err := verifier.Verify(ctx, rawIDToken)
	if err != nil {
		return empty, fmt.Errorf("verify id_token: %w", err)
	}
	if idToken.Nonce != nonce {
		return empty, fmt.Errorf("nonce mismatch")
	}

	var claims struct {
		Email             string `json:"email"`
		EmailVerified     bool   `json:"email_verified"`
		Name              string `json:"name"`
		PreferredUsername string `json:"preferred_username"`
	}
	if err := idToken.Claims(&claims); err != nil {
		return empty, fmt.Errorf("parse claims: %w", err)
	}
	return OIDCIdentity{
		Subject:           idToken.Subject,
		Email:             claims.Email,
		EmailVerified:     claims.EmailVerified,
		Name:              claims.Name,
		PreferredUsername: claims.PreferredUsername,
	}, nil
}

func randomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// RandomState is a helper for SAML RelayState.
func RandomState() (string, error) {
	return randomToken(16)
}

// EncodeStateCookie packs a short-lived value for round-trip (base64).
func EncodeStateCookie(v string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(v))
}

// DecodeStateCookie unpacks EncodeStateCookie.
func DecodeStateCookie(v string) (string, error) {
	b, err := base64.RawURLEncoding.DecodeString(v)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// UsernameFromOIDC picks a username candidate from OIDC claims.
func UsernameFromOIDC(preferred, email, subject string) string {
	if strings.TrimSpace(preferred) != "" {
		return preferred
	}
	if strings.TrimSpace(email) != "" {
		return strings.Split(email, "@")[0]
	}
	return "oidc-" + subject
}
