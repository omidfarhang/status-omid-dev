package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/db"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/secretbox"
)

var (
	ErrUnauthorized = errors.New("unauthorized")
	ErrForbidden    = errors.New("forbidden")
	ErrNotFound     = errors.New("not found")
)

// Store handles session and user persistence.
type Store struct {
	DB         *db.DB
	SessionTTL time.Duration
	// Secrets encrypts TOTP seeds and SSO secrets at rest when configured
	// (SECRETS_ENCRYPTION_KEY).
	Secrets *secretbox.Box
}

func (s *Store) secretsBox() *secretbox.Box {
	if s != nil && s.Secrets != nil {
		return s.Secrets
	}
	return &secretbox.Box{}
}

// UserCount returns the number of users.
func (s *Store) UserCount(ctx context.Context) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

// NeedsSetup reports whether bootstrap is required.
func (s *Store) NeedsSetup(ctx context.Context) (bool, error) {
	n, err := s.UserCount(ctx)
	if err != nil {
		return false, err
	}
	return n == 0, nil
}

// CreateSession issues a new opaque session token for the user.
// Returns the plaintext token (to set as cookie) and the session row.
func (s *Store) CreateSession(ctx context.Context, userID int64) (token string, sess *models.Session, err error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", nil, err
	}
	token = hex.EncodeToString(raw)
	hash := HashToken(token)
	expires := time.Now().UTC().Add(s.SessionTTL)
	id, err := s.DB.ExecInsertID(ctx,
		`INSERT INTO sessions (user_id, token_hash, expires_at) VALUES (?, ?, ?)`,
		userID, hash, expires.Format(time.RFC3339Nano),
	)
	if err != nil {
		return "", nil, err
	}
	return token, &models.Session{
		ID:        id,
		UserID:    userID,
		TokenHash: hash,
		ExpiresAt: expires,
		CreatedAt: time.Now().UTC(),
	}, nil
}

// DeleteSessionByToken removes a session identified by its plaintext token.
func (s *Store) DeleteSessionByToken(ctx context.Context, token string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, HashToken(token))
	return err
}

// DeleteSessionsForUser removes all sessions for a user.
func (s *Store) DeleteSessionsForUser(ctx context.Context, userID int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, userID)
	return err
}

// DeleteExpiredSessions prunes expired sessions.
func (s *Store) DeleteExpiredSessions(ctx context.Context) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at < ?`, now)
	return err
}

// UserFromToken resolves a session cookie token to a user.
func (s *Store) UserFromToken(ctx context.Context, token string) (*models.User, error) {
	if token == "" {
		return nil, ErrUnauthorized
	}
	hash := HashToken(token)
	var userID int64
	var expiresStr string
	err := s.DB.QueryRowContext(ctx,
		`SELECT user_id, expires_at FROM sessions WHERE token_hash = ?`, hash,
	).Scan(&userID, &expiresStr)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrUnauthorized
	}
	if err != nil {
		return nil, err
	}
	expires, err := time.Parse(time.RFC3339Nano, expiresStr)
	if err != nil {
		expires, err = time.Parse(time.RFC3339, expiresStr)
		if err != nil {
			return nil, fmt.Errorf("parse session expiry: %w", err)
		}
	}
	if time.Now().UTC().After(expires) {
		_, _ = s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, hash)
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
		_, _ = s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, hash)
		return nil, ErrUnauthorized
	}
	return u, nil
}

// HashToken returns a hex SHA-256 of the token for at-rest storage.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
