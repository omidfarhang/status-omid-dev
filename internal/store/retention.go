package store

import (
	"context"
	"strconv"
	"time"
)

// RetentionBatchSize is the max rows deleted per statement during retention prune.
// Keeps long-running deletes from locking the writer for one huge transaction.
const RetentionBatchSize = 5000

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

// PruneResults deletes raw results older than the given cutoff (checked_at),
// in batches of RetentionBatchSize.
func (s *Store) PruneResults(ctx context.Context, olderThan time.Time) (int64, error) {
	return s.pruneBatched(ctx, `
		DELETE FROM results
		WHERE id IN (
			SELECT id FROM results
			WHERE checked_at < ?
			ORDER BY checked_at
			LIMIT ?
		)
	`, olderThan)
}

// PruneAlertEvents deletes alert_events older than the given cutoff (created_at),
// in batches of RetentionBatchSize.
func (s *Store) PruneAlertEvents(ctx context.Context, olderThan time.Time) (int64, error) {
	return s.pruneBatched(ctx, `
		DELETE FROM alert_events
		WHERE id IN (
			SELECT id FROM alert_events
			WHERE created_at < ?
			ORDER BY created_at
			LIMIT ?
		)
	`, olderThan)
}

// PruneResolvedIncidents deletes resolved incidents older than the given cutoff
// (resolved_at). incident_updates cascade via FK. Open incidents are kept.
func (s *Store) PruneResolvedIncidents(ctx context.Context, olderThan time.Time) (int64, error) {
	cutoff := formatTime(olderThan)
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		res, err := s.DB.ExecContext(ctx, `
			DELETE FROM incidents
			WHERE id IN (
				SELECT id FROM incidents
				WHERE status = 'resolved'
				  AND resolved_at IS NOT NULL
				  AND resolved_at < ?
				ORDER BY resolved_at
				LIMIT ?
			)
		`, cutoff, RetentionBatchSize)
		if err != nil {
			return total, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return total, err
		}
		total += n
		if n < int64(RetentionBatchSize) {
			return total, nil
		}
	}
}

func (s *Store) pruneBatched(ctx context.Context, deleteSQL string, olderThan time.Time) (int64, error) {
	cutoff := formatTime(olderThan)
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		res, err := s.DB.ExecContext(ctx, deleteSQL, cutoff, RetentionBatchSize)
		if err != nil {
			return total, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return total, err
		}
		total += n
		if n < int64(RetentionBatchSize) {
			return total, nil
		}
	}
}
