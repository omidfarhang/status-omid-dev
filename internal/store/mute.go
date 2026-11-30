package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// SetMuteUntil sets or clears a check mute end time. nil clears mute.
func (s *Store) SetMuteUntil(ctx context.Context, checkID int64, until *time.Time) error {
	var mute any
	if until != nil {
		mute = formatTime(*until)
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE checks SET mute_until = ? WHERE id = ?`, mute, checkID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// ClearExpiredMutes nulls mute_until when the end time has passed.
func (s *Store) ClearExpiredMutes(ctx context.Context, now time.Time) ([]int64, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT id FROM checks
		WHERE mute_until IS NOT NULL AND mute_until <= ?
	`, formatTime(now))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, nil
	}
	_, err = s.DB.ExecContext(ctx, `
		UPDATE checks SET mute_until = NULL
		WHERE mute_until IS NOT NULL AND mute_until <= ?
	`, formatTime(now))
	if err != nil {
		return nil, err
	}
	return ids, nil
}

// IsCheckMuted reports whether alert paging should be suppressed for the check:
// either an ad-hoc mute_until is still in the future, or an active maintenance window covers it.
func (s *Store) IsCheckMuted(ctx context.Context, checkID int64, now time.Time) (bool, error) {
	var mute sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT mute_until FROM checks WHERE id = ?`, checkID).Scan(&mute)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	if err != nil {
		return false, err
	}
	t, err := nullTime(mute)
	if err != nil {
		return false, err
	}
	if t != nil && t.After(now) {
		return true, nil
	}
	return s.IsCheckInMaintenanceWindow(ctx, checkID, now)
}
