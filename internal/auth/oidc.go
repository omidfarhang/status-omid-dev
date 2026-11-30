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

// OIDCFlow holds a short-lived OAuth state for CSRF protection.
type OIDCFlow struct {
	State     string
	Nonce     string
	ExpiresAt time.Time
}

// OIDCManager caches the provider and pending login states.
type OIDCManager struct {
	mu       sync.Mutex
	provider *oidc.Provider
	issuer   string
	states   map[string]OIDCFlow
}

// NewOIDCManager creates an empty OIDC manager.
func NewOIDCManager() *OIDCManager {
	return &OIDCManager{states: map[string]OIDCFlow{}}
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

// BeginLogin returns the IdP auth URL and stores state/nonce.
func (m *OIDCManager) BeginLogin(ctx context.Context, cfg models.SSOConfig, redirectURL string) (authURL string, err error) {
	if !cfg.OIDC.Enabled {
		return "", fmt.Errorf("OIDC is not enabled")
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
	m.mu.Lock()
	m.pruneLocked()
	m.states[state] = OIDCFlow{State: state, Nonce: nonce, ExpiresAt: time.Now().UTC().Add(10 * time.Minute)}
	m.mu.Unlock()

	oc := m.oauthConfig(cfg, redirectURL, provider)
	return oc.AuthCodeURL(state, oidc.Nonce(nonce)), nil
}

// CompleteLogin exchanges the code, verifies the ID token, and returns identity claims.
func (m *OIDCManager) CompleteLogin(ctx context.Context, cfg models.SSOConfig, redirectURL, code, state string) (subject, email, name, preferredUsername string, err error) {
	if !cfg.OIDC.Enabled {
		return "", "", "", "", fmt.Errorf("OIDC is not enabled")
	}
	m.mu.Lock()
	flow, ok := m.states[state]
	if ok {
		delete(m.states, state)
	}
	m.mu.Unlock()
	if !ok || time.Now().UTC().After(flow.ExpiresAt) {
		return "", "", "", "", fmt.Errorf("invalid or expired OIDC state")
	}

	provider, err := m.getProvider(ctx, cfg.OIDC.Issuer)
	if err != nil {
		return "", "", "", "", err
	}
	oc := m.oauthConfig(cfg, redirectURL, provider)
	token, err := oc.Exchange(ctx, code)
	if err != nil {
		return "", "", "", "", fmt.Errorf("token exchange: %w", err)
	}
	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok || rawIDToken == "" {
		return "", "", "", "", fmt.Errorf("id_token missing from token response")
	}
	verifier := provider.Verifier(&oidc.Config{ClientID: cfg.OIDC.ClientID})
	idToken, err := verifier.Verify(ctx, rawIDToken)
	if err != nil {
		return "", "", "", "", fmt.Errorf("verify id_token: %w", err)
	}
	if idToken.Nonce != flow.Nonce {
		return "", "", "", "", fmt.Errorf("nonce mismatch")
	}

	var claims struct {
		Email             string `json:"email"`
		EmailVerified     bool   `json:"email_verified"`
		Name              string `json:"name"`
		PreferredUsername string `json:"preferred_username"`
	}
	if err := idToken.Claims(&claims); err != nil {
		return "", "", "", "", fmt.Errorf("parse claims: %w", err)
	}
	return idToken.Subject, claims.Email, claims.Name, claims.PreferredUsername, nil
}

func (m *OIDCManager) pruneLocked() {
	now := time.Now().UTC()
	for k, v := range m.states {
		if now.After(v.ExpiresAt) {
			delete(m.states, k)
		}
	}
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
