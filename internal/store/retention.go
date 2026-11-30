package store

import (
	"context"
	"strconv"
	"time"
)

// RetentionDays returns the configured main retention (settings table), falling
// back to fallback when unset or invalid.
func (s *Store) RetentionDays(ctx context.Context, fallback int) int {
	if fallback < 1 {
		fallback = 30
	}
	var v string
	err := s.DB.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = 'retention_days'`).Scan(&v)
	if err != nil {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return fallback
	}
	return n
}

// PruneResults deletes raw results older than the given cutoff (checked_at).
func (s *Store) PruneResults(ctx context.Context, olderThan time.Time) (int64, error) {
	res, err := s.DB.ExecContext(ctx, `
		DELETE FROM results WHERE checked_at < ?
	`, formatTime(olderThan))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
