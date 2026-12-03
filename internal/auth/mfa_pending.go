package auth

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
)

const mfaPendingTTL = 5 * time.Minute

// CreateMFAPending issues a short-lived token after password verification when 2FA is required.
func (s *Store) CreateMFAPending(ctx context.Context, userID int64) (token string, err error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	token = hex.EncodeToString(raw)
	expires := time.Now().UTC().Add(mfaPendingTTL)
	_, err = s.DB.ExecContext(ctx, `
		INSERT INTO mfa_pending (token_hash, user_id, expires_at) VALUES (?, ?, ?)
	`, HashToken(token), userID, expires.Format(time.RFC3339Nano))
	if err != nil {
		return "", err
	}
	return token, nil
}

// ConsumeMFAPending validates and deletes a pending MFA token, returning the user.
func (s *Store) ConsumeMFAPending(ctx context.Context, token string) (*models.User, error) {
	u, err := s.PeekMFAPending(ctx, token)
	if err != nil {
		return nil, err
	}
	_, _ = s.DB.ExecContext(ctx, `DELETE FROM mfa_pending WHERE token_hash = ?`, HashToken(token))
	return u, nil
}

// PeekMFAPending validates a pending MFA token without consuming it.
func (s *Store) PeekMFAPending(ctx context.Context, token string) (*models.User, error) {
	if token == "" {
		return nil, ErrUnauthorized
	}
	hash := HashToken(token)
	var userID int64
	var expiresStr string
	err := s.DB.QueryRowContext(ctx,
		`SELECT user_id, expires_at FROM mfa_pending WHERE token_hash = ?`, hash,
	).Scan(&userID, &expiresStr)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrUnauthorized
	}
	if err != nil {
		return nil, err
	}
	expires, err := parseTime(expiresStr)
	if err != nil {
		return nil, fmt.Errorf("parse mfa pending expiry: %w", err)
	}
	if time.Now().UTC().After(expires) {
		_, _ = s.DB.ExecContext(ctx, `DELETE FROM mfa_pending WHERE token_hash = ?`, hash)
		return nil, ErrUnauthorized
	}
	u, err := s.GetUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, ErrUnauthorized
		}
		return nil, err
	}
	if u.Disabled {
		_, _ = s.DB.ExecContext(ctx, `DELETE FROM mfa_pending WHERE token_hash = ?`, hash)
		return nil, ErrUnauthorized
	}
	return u, nil
}

// DeleteExpiredMFAPending removes expired MFA challenge tokens.
func (s *Store) DeleteExpiredMFAPending(ctx context.Context) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.DB.ExecContext(ctx, `DELETE FROM mfa_pending WHERE expires_at < ?`, now)
	return err
}

func parseTime(s string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err == nil {
		return t, nil
	}
	return time.Parse(time.RFC3339, s)
}
