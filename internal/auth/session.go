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

	"github.com/omidfarhang/status-omid-dev/internal/models"
)

var (
	ErrUnauthorized = errors.New("unauthorized")
	ErrNotFound     = errors.New("not found")
)

// Store handles session and user persistence.
type Store struct {
	DB         *sql.DB
	SessionTTL time.Duration
}

// UserCount returns the number of admin users.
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

// CreateUser inserts an admin user and returns it.
func (s *Store) CreateUser(ctx context.Context, username, passwordHash, theme string) (*models.User, error) {
	if theme == "" {
		theme = "system"
	}
	res, err := s.DB.ExecContext(ctx,
		`INSERT INTO users (username, password_hash, theme) VALUES (?, ?, ?)`,
		username, passwordHash, theme,
	)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return s.GetUserByID(ctx, id)
}

// GetUserByID loads a user by id.
func (s *Store) GetUserByID(ctx context.Context, id int64) (*models.User, error) {
	var u models.User
	var created string
	err := s.DB.QueryRowContext(ctx,
		`SELECT id, username, password_hash, theme, created_at FROM users WHERE id = ?`, id,
	).Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Theme, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	u.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	return &u, nil
}

// GetUserByUsername loads a user by username (case-insensitive).
func (s *Store) GetUserByUsername(ctx context.Context, username string) (*models.User, error) {
	var u models.User
	var created string
	err := s.DB.QueryRowContext(ctx,
		`SELECT id, username, password_hash, theme, created_at FROM users WHERE username = ? COLLATE NOCASE`,
		username,
	).Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Theme, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	u.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	return &u, nil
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
	res, err := s.DB.ExecContext(ctx,
		`INSERT INTO sessions (user_id, token_hash, expires_at) VALUES (?, ?, ?)`,
		userID, hash, expires.Format(time.RFC3339Nano),
	)
	if err != nil {
		return "", nil, err
	}
	id, err := res.LastInsertId()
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
	return s.GetUserByID(ctx, userID)
}

// HashToken returns a hex SHA-256 of the token for at-rest storage.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
