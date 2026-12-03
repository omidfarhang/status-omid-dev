package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

const oidcLoginStateTTL = 10 * time.Minute

// PutOIDCLoginState stores a short-lived OAuth state/nonce for the OIDC callback.
// Rows are shared across HA replicas via the main database.
func (s *Store) PutOIDCLoginState(ctx context.Context, state, nonce string, expiresAt time.Time) error {
	if s == nil || s.DB == nil {
		return fmt.Errorf("oidc state store is not configured")
	}
	if state == "" || nonce == "" {
		return fmt.Errorf("oidc state and nonce are required")
	}
	_, err := s.DB.ExecContext(ctx, `
		INSERT INTO oidc_login_states (state, nonce, expires_at) VALUES (?, ?, ?)
	`, state, nonce, expiresAt.UTC().Format(time.RFC3339Nano))
	return err
}

// ConsumeOIDCLoginState atomically loads and deletes a pending OIDC login state.
// Returns ErrNotFound when the state is missing or expired.
func (s *Store) ConsumeOIDCLoginState(ctx context.Context, state string) (nonce string, err error) {
	if s == nil || s.DB == nil {
		return "", fmt.Errorf("oidc state store is not configured")
	}
	if state == "" {
		return "", ErrNotFound
	}
	var expiresStr string
	err = s.DB.QueryRowContext(ctx, `
		DELETE FROM oidc_login_states WHERE state = ?
		RETURNING nonce, expires_at
	`, state).Scan(&nonce, &expiresStr)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	expires, err := parseTime(expiresStr)
	if err != nil {
		return "", fmt.Errorf("parse oidc state expiry: %w", err)
	}
	if time.Now().UTC().After(expires) {
		return "", ErrNotFound
	}
	return nonce, nil
}

// DeleteExpiredOIDCLoginStates removes expired OIDC login rows.
func (s *Store) DeleteExpiredOIDCLoginStates(ctx context.Context) error {
	if s == nil || s.DB == nil {
		return nil
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.DB.ExecContext(ctx, `DELETE FROM oidc_login_states WHERE expires_at < ?`, now)
	return err
}
