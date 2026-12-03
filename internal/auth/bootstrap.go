package auth

import (
	"context"
	"fmt"
	"strings"

	"github.com/omidfarhang/status-omid-dev/internal/db"
	"github.com/omidfarhang/status-omid-dev/internal/models"
)

// BootstrapAdmin creates the first admin user and seeds the built-in local agent.
// It fails if any users already exist.
func (s *Store) BootstrapAdmin(ctx context.Context, username, password string) (*models.User, error) {
	username = strings.TrimSpace(username)
	if username == "" {
		return nil, fmt.Errorf("username is required")
	}
	if len(password) < 8 {
		return nil, fmt.Errorf("password must be at least 8 characters")
	}

	needs, err := s.NeedsSetup(ctx)
	if err != nil {
		return nil, err
	}
	if !needs {
		return nil, fmt.Errorf("setup already completed")
	}

	hash, err := HashPassword(password)
	if err != nil {
		return nil, err
	}

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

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
