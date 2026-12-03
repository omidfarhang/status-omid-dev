package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/omidfarhang/status-omid-dev/internal/db"
	"github.com/omidfarhang/status-omid-dev/internal/models"
)

// ErrSetupCompleted is returned when first-admin bootstrap is attempted after users exist.
var ErrSetupCompleted = errors.New("setup already completed")

// bootstrapLockKey is a Postgres transaction-scoped advisory lock dedicated to first-admin setup.
// Distinct from ha.LeaderLockKey so HA election and bootstrap never contend.
const bootstrapLockKey int64 = 0x53746174757302 // "Status" + 0x02

// bootstrapMu serializes bootstrap within a single process (SQLite / single replica).
var bootstrapMu sync.Mutex

// BootstrapAdmin creates the first admin user and seeds the built-in local agent.
// It is atomic: concurrent callers race under a process mutex plus (on Postgres) a
// transaction-scoped advisory lock, and only one admin can be created.
func (s *Store) BootstrapAdmin(ctx context.Context, username, password string) (*models.User, error) {
	username = strings.TrimSpace(username)
	if username == "" {
		return nil, fmt.Errorf("username is required")
	}
	if len(password) < 8 {
		return nil, fmt.Errorf("password must be at least 8 characters")
	}

	hash, err := HashPassword(password)
	if err != nil {
		return nil, err
	}

	bootstrapMu.Lock()
	defer bootstrapMu.Unlock()

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	if s.DB.Dialect == db.Postgres {
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(?)`, bootstrapLockKey); err != nil {
			return nil, fmt.Errorf("bootstrap lock: %w", err)
		}
	}

	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&n); err != nil {
		return nil, err
	}
	if n > 0 {
		return nil, ErrSetupCompleted
	}

	userID, err := tx.ExecInsertID(ctx, `
		INSERT INTO users (username, password_hash, theme, role, email, display_name, auth_provider, disabled)
		VALUES (?, ?, 'system', 'admin', '', '', 'local', 0)
	`, username, hash)
	if err != nil {
		return nil, err
	}

	if err := seedLocalAgent(ctx, tx); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return s.GetUserByID(ctx, userID)
}

func seedLocalAgent(ctx context.Context, tx *db.Tx) error {
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM agents WHERE slug = 'local'`).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO agents (name, slug, online, labels_json, status_page_config_json, version, control_direction)
		VALUES ('Local', 'local', 1, '{}', '{}', 'builtin', 'agent_to_main')
	`)
	return err
}

// EnsureLocalAgent seeds the built-in local agent if missing (safe to call on every start).
func EnsureLocalAgent(ctx context.Context, database *db.DB) error {
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := seedLocalAgent(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}
