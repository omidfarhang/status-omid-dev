package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
)

// CreateMaintenanceWindowInput creates a scheduled maintenance window.
type CreateMaintenanceWindowInput struct {
	Title           string
	Description     string
	StartsAt        time.Time
	EndsAt          time.Time
	Timezone        string
	Recurrence      string
	RecurrenceUntil *time.Time
	Enabled         bool
	CheckIDs        []int64
}

// UpdateMaintenanceWindowInput updates a maintenance window.
type UpdateMaintenanceWindowInput struct {
	Title           string
	Description     string
	StartsAt        time.Time
	EndsAt          time.Time
	Timezone        string
	Recurrence      string
	RecurrenceUntil *time.Time
	Enabled         bool
	CheckIDs        []int64
}

// ListMaintenanceWindowsFilter pages and optionally team-scopes maintenance windows.
type ListMaintenanceWindowsFilter struct {
	Limit        int
	Offset       int
	ApplyTeamACL bool
	TeamIDs      []int64
}

func (f ListMaintenanceWindowsFilter) maintenanceWhere(args []any) (string, []any) {
	where := ` WHERE 1=1`
	if !f.ApplyTeamACL {
		return where, args
	}
	// Empty check set = all checks (visible). Otherwise require ≥1 accessible check.
	where += ` AND (
		NOT EXISTS (
			SELECT 1 FROM maintenance_window_checks mwc WHERE mwc.window_id = maintenance_windows.id
		)
		OR EXISTS (
			SELECT 1 FROM maintenance_window_checks mwc
			INNER JOIN checks c ON c.id = mwc.check_id
			WHERE mwc.window_id = maintenance_windows.id
			  AND (c.team_id IS NULL`
	if len(f.TeamIDs) > 0 {
		placeholders := make([]string, len(f.TeamIDs))
		for i, id := range f.TeamIDs {
			placeholders[i] = "?"
			args = append(args, id)
		}
		where += ` OR c.team_id IN (` + strings.Join(placeholders, ",") + `)`
	}
	where += `)
		)
	)`
	return where, args
}

// ListMaintenanceWindows returns windows ordered by starts_at and the total matching count.
func (s *Store) ListMaintenanceWindows(ctx context.Context, f ListMaintenanceWindowsFilter) ([]models.MaintenanceWindow, int, error) {
	f.Limit, f.Offset = NormalizePage(f.Limit, f.Offset)

	countArgs := []any{}
	where, countArgs := f.maintenanceWhere(countArgs)
	var total int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM maintenance_windows`+where, countArgs...).Scan(&total); err != nil {
		return nil, 0, err
	}

	listArgs := []any{}
	where, listArgs = f.maintenanceWhere(listArgs)
	q := `
		SELECT id, title, description, starts_at, ends_at, timezone, recurrence,
		       recurrence_until, enabled, created_at
		FROM maintenance_windows` + where + `
		ORDER BY starts_at ASC, id ASC`
	q, listArgs = appendLimitOffset(q, listArgs, f.Limit, f.Offset)

	rows, err := s.DB.QueryContext(ctx, q, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []models.MaintenanceWindow
	for rows.Next() {
		w, err := scanMaintenanceWindow(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, w)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	// Load check IDs after closing the parent cursor (SQLite single-conn safe).
	windowIDs := make([]int64, len(out))
	for i := range out {
		windowIDs[i] = out[i].ID
	}
	byWindow, err := s.maintenanceWindowCheckIDsByWindowIDs(ctx, windowIDs)
	if err != nil {
		return nil, 0, err
	}
	now := time.Now().UTC()
	for i := range out {
		ids := byWindow[out[i].ID]
		if ids == nil {
			ids = []int64{}
		}
		out[i].CheckIDs = ids
		out[i].Active = WindowIsActive(out[i], now)
	}
	if out == nil {
		out = []models.MaintenanceWindow{}
	}
	return out, total, nil
}

// GetMaintenanceWindow returns one window by id.
func (s *Store) GetMaintenanceWindow(ctx context.Context, id int64) (*models.MaintenanceWindow, error) {
	row := s.DB.QueryRowContext(ctx, `
		SELECT id, title, description, starts_at, ends_at, timezone, recurrence,
		       recurrence_until, enabled, created_at
		FROM maintenance_windows WHERE id = ?
	`, id)
	w, err := scanMaintenanceWindow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	ids, err := s.maintenanceWindowCheckIDs(ctx, w.ID)
	if err != nil {
		return nil, err
	}
	w.CheckIDs = ids
	w.Active = WindowIsActive(w, time.Now().UTC())
	return &w, nil
}

func scanMaintenanceWindow(row scannable) (models.MaintenanceWindow, error) {
	var w models.MaintenanceWindow
	var starts, ends, created string
	var recUntil sql.NullString
	var enabled int
	if err := row.Scan(
		&w.ID, &w.Title, &w.Description, &starts, &ends, &w.Timezone, &w.Recurrence,
		&recUntil, &enabled, &created,
	); err != nil {
		return w, err
	}
	var err error
	if w.StartsAt, err = parseTime(starts); err != nil {
		return w, err
	}
	if w.EndsAt, err = parseTime(ends); err != nil {
		return w, err
	}
	if w.CreatedAt, err = parseTime(created); err != nil {
		return w, err
	}
	t, err := nullTime(recUntil)
	if err != nil {
		return w, err
	}
	w.RecurrenceUntil = t
	w.Enabled = enabled == 1
	if w.CheckIDs == nil {
		w.CheckIDs = []int64{}
	}
	return w, nil
}

func (s *Store) maintenanceWindowCheckIDs(ctx context.Context, windowID int64) ([]int64, error) {
	byWindow, err := s.maintenanceWindowCheckIDsByWindowIDs(ctx, []int64{windowID})
	if err != nil {
		return nil, err
	}
	ids := byWindow[windowID]
	if ids == nil {
		ids = []int64{}
	}
	return ids, nil
}

// maintenanceWindowCheckIDsByWindowIDs loads covered checks for many windows in one query.
func (s *Store) maintenanceWindowCheckIDsByWindowIDs(ctx context.Context, windowIDs []int64) (map[int64][]int64, error) {
	out := make(map[int64][]int64, len(windowIDs))
	for _, id := range windowIDs {
		out[id] = []int64{}
	}
	if len(windowIDs) == 0 {
		return out, nil
	}
	placeholders := make([]string, len(windowIDs))
	args := make([]any, len(windowIDs))
	for i, id := range windowIDs {
		placeholders[i] = "?"
		args[i] = id
	}
	rows, err := s.DB.QueryContext(ctx, fmt.Sprintf(`
		SELECT window_id, check_id
		FROM maintenance_window_checks
		WHERE window_id IN (%s)
		ORDER BY window_id ASC, check_id ASC
	`, strings.Join(placeholders, ",")), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var windowID, checkID int64
		if err := rows.Scan(&windowID, &checkID); err != nil {
			return nil, err
		}
		out[windowID] = append(out[windowID], checkID)
	}
	return out, rows.Err()
}

func normalizeMaintenanceInput(title, description, timezone, recurrence string, starts, ends time.Time, recUntil *time.Time, checkIDs []int64) (CreateMaintenanceWindowInput, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return CreateMaintenanceWindowInput{}, fmt.Errorf("title is required")
	}
	starts = starts.UTC()
	ends = ends.UTC()
	if !ends.After(starts) {
		return CreateMaintenanceWindowInput{}, fmt.Errorf("ends_at must be after starts_at")
	}
	tz := strings.TrimSpace(timezone)
	if tz == "" {
		tz = "UTC"
	}
	if _, err := time.LoadLocation(tz); err != nil {
		return CreateMaintenanceWindowInput{}, fmt.Errorf("invalid timezone %q", tz)
	}
	rec := strings.ToLower(strings.TrimSpace(recurrence))
	switch rec {
	case models.RecurrenceNone, models.RecurrenceDaily, models.RecurrenceWeekly, models.RecurrenceMonthly:
	default:
		return CreateMaintenanceWindowInput{}, fmt.Errorf("recurrence must be empty, daily, weekly, or monthly")
	}
	var until *time.Time
	if recUntil != nil {
		u := recUntil.UTC()
		if !u.After(starts) {
			return CreateMaintenanceWindowInput{}, fmt.Errorf("recurrence_until must be after starts_at")
		}
		until = &u
	}
	if rec == models.RecurrenceNone {
		until = nil
	}
	ids := uniquePositiveIDs(checkIDs)
	return CreateMaintenanceWindowInput{
		Title:           title,
		Description:     description,
		StartsAt:        starts,
		EndsAt:          ends,
		Timezone:        tz,
		Recurrence:      rec,
		RecurrenceUntil: until,
		CheckIDs:        ids,
	}, nil
}

func uniquePositiveIDs(ids []int64) []int64 {
	seen := map[int64]struct{}{}
	var out []int64
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	if out == nil {
		out = []int64{}
	}
	return out
}

// CreateMaintenanceWindow inserts a window and optional check associations.
// Empty CheckIDs means the window applies to all checks.
func (s *Store) CreateMaintenanceWindow(ctx context.Context, in CreateMaintenanceWindowInput) (*models.MaintenanceWindow, error) {
	norm, err := normalizeMaintenanceInput(in.Title, in.Description, in.Timezone, in.Recurrence, in.StartsAt, in.EndsAt, in.RecurrenceUntil, in.CheckIDs)
	if err != nil {
		return nil, err
	}
	norm.Enabled = in.Enabled
	if err := s.validateCheckIDsExist(ctx, norm.CheckIDs); err != nil {
		return nil, err
	}

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	enabled := 0
	if norm.Enabled {
		enabled = 1
	}
	var recUntil any
	if norm.RecurrenceUntil != nil {
		recUntil = formatTime(*norm.RecurrenceUntil)
	}
	id, err := tx.ExecInsertID(ctx, `
		INSERT INTO maintenance_windows
			(title, description, starts_at, ends_at, timezone, recurrence, recurrence_until, enabled)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, norm.Title, norm.Description, formatTime(norm.StartsAt), formatTime(norm.EndsAt),
		norm.Timezone, norm.Recurrence, recUntil, enabled)
	if err != nil {
		return nil, err
	}
	for _, checkID := range norm.CheckIDs {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO maintenance_window_checks (window_id, check_id) VALUES (?, ?)
		`, id, checkID); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetMaintenanceWindow(ctx, id)
}

// UpdateMaintenanceWindow replaces window fields and check associations.
func (s *Store) UpdateMaintenanceWindow(ctx context.Context, id int64, in UpdateMaintenanceWindowInput) (*models.MaintenanceWindow, error) {
	if _, err := s.GetMaintenanceWindow(ctx, id); err != nil {
		return nil, err
	}
	norm, err := normalizeMaintenanceInput(in.Title, in.Description, in.Timezone, in.Recurrence, in.StartsAt, in.EndsAt, in.RecurrenceUntil, in.CheckIDs)
	if err != nil {
		return nil, err
	}
	norm.Enabled = in.Enabled
	if err := s.validateCheckIDsExist(ctx, norm.CheckIDs); err != nil {
		return nil, err
	}

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	enabled := 0
	if norm.Enabled {
		enabled = 1
	}
	var recUntil any
	if norm.RecurrenceUntil != nil {
		recUntil = formatTime(*norm.RecurrenceUntil)
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE maintenance_windows
		SET title = ?, description = ?, starts_at = ?, ends_at = ?, timezone = ?,
		    recurrence = ?, recurrence_until = ?, enabled = ?
		WHERE id = ?
	`, norm.Title, norm.Description, formatTime(norm.StartsAt), formatTime(norm.EndsAt),
		norm.Timezone, norm.Recurrence, recUntil, enabled, id)
	if err != nil {
		return nil, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return nil, ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM maintenance_window_checks WHERE window_id = ?`, id); err != nil {
		return nil, err
	}
	for _, checkID := range norm.CheckIDs {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO maintenance_window_checks (window_id, check_id) VALUES (?, ?)
		`, id, checkID); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetMaintenanceWindow(ctx, id)
}

// DeleteMaintenanceWindow deletes a window and its check associations.
func (s *Store) DeleteMaintenanceWindow(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM maintenance_windows WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) validateCheckIDsExist(ctx context.Context, ids []int64) error {
	for _, id := range ids {
		var exists int
		err := s.DB.QueryRowContext(ctx, `SELECT 1 FROM checks WHERE id = ?`, id).Scan(&exists)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("check %d not found", id)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// WindowIsActive reports whether the window covers the given instant.
func WindowIsActive(w models.MaintenanceWindow, now time.Time) bool {
	if !w.Enabled {
		return false
	}
	now = now.UTC()
	occStart, occEnd, ok := windowOccurrenceContaining(w, now)
	if !ok {
		return false
	}
	return !now.Before(occStart) && now.Before(occEnd)
}

// windowOccurrenceContaining returns the occurrence interval that contains now, if any.
func windowOccurrenceContaining(w models.MaintenanceWindow, now time.Time) (start, end time.Time, ok bool) {
	now = now.UTC()
	duration := w.EndsAt.Sub(w.StartsAt)
	if duration <= 0 {
		return time.Time{}, time.Time{}, false
	}

	if w.Recurrence == models.RecurrenceNone || w.Recurrence == "" {
		if !now.Before(w.StartsAt) && now.Before(w.EndsAt) {
			return w.StartsAt, w.EndsAt, true
		}
		return time.Time{}, time.Time{}, false
	}

	if now.Before(w.StartsAt) {
		return time.Time{}, time.Time{}, false
	}
	if w.RecurrenceUntil != nil && !now.Before(*w.RecurrenceUntil) {
		return time.Time{}, time.Time{}, false
	}

	loc, err := time.LoadLocation(w.Timezone)
	if err != nil {
		loc = time.UTC
	}
	startLocal := w.StartsAt.In(loc)
	localNow := now.In(loc)

	var candidateLocal time.Time
	switch w.Recurrence {
	case models.RecurrenceDaily:
		candidateLocal = time.Date(localNow.Year(), localNow.Month(), localNow.Day(),
			startLocal.Hour(), startLocal.Minute(), startLocal.Second(), startLocal.Nanosecond(), loc)
		if localNow.Before(candidateLocal) {
			candidateLocal = candidateLocal.AddDate(0, 0, -1)
		}
	case models.RecurrenceWeekly:
		candidateLocal = time.Date(localNow.Year(), localNow.Month(), localNow.Day(),
			startLocal.Hour(), startLocal.Minute(), startLocal.Second(), startLocal.Nanosecond(), loc)
		for candidateLocal.Weekday() != startLocal.Weekday() {
			candidateLocal = candidateLocal.AddDate(0, 0, -1)
		}
		if localNow.Before(candidateLocal) {
			candidateLocal = candidateLocal.AddDate(0, 0, -7)
		}
	case models.RecurrenceMonthly:
		day := startLocal.Day()
		y, m := localNow.Year(), localNow.Month()
		candidateLocal = clampMonthDay(y, m, day, startLocal, loc)
		if localNow.Before(candidateLocal) {
			y, m = prevMonth(y, m)
			candidateLocal = clampMonthDay(y, m, day, startLocal, loc)
		}
	default:
		return time.Time{}, time.Time{}, false
	}

	occStart := candidateLocal.UTC()
	if occStart.Before(w.StartsAt) {
		return time.Time{}, time.Time{}, false
	}
	if w.RecurrenceUntil != nil && !occStart.Before(*w.RecurrenceUntil) {
		return time.Time{}, time.Time{}, false
	}
	occEnd := occStart.Add(duration)
	if now.Before(occStart) || !now.Before(occEnd) {
		return time.Time{}, time.Time{}, false
	}
	return occStart, occEnd, true
}

func clampMonthDay(year int, month time.Month, day int, clock time.Time, loc *time.Location) time.Time {
	// Last day of month if day overflows (e.g. Jan 31 → Feb 28).
	firstNext := time.Date(year, month+1, 1, 0, 0, 0, 0, loc)
	lastDay := firstNext.AddDate(0, 0, -1).Day()
	if day > lastDay {
		day = lastDay
	}
	return time.Date(year, month, day, clock.Hour(), clock.Minute(), clock.Second(), clock.Nanosecond(), loc)
}

func prevMonth(year int, month time.Month) (int, time.Month) {
	month--
	if month < 1 {
		month = 12
		year--
	}
	return year, month
}

// NextOccurrence returns the current or next occurrence start/end at or after from.
func NextOccurrence(w models.MaintenanceWindow, from time.Time) (start, end time.Time, ok bool) {
	from = from.UTC()
	duration := w.EndsAt.Sub(w.StartsAt)
	if duration <= 0 || !w.Enabled {
		return time.Time{}, time.Time{}, false
	}

	if w.Recurrence == models.RecurrenceNone || w.Recurrence == "" {
		if !from.Before(w.EndsAt) {
			return time.Time{}, time.Time{}, false
		}
		return w.StartsAt, w.EndsAt, true
	}

	if w.RecurrenceUntil != nil && !from.Before(*w.RecurrenceUntil) {
		return time.Time{}, time.Time{}, false
	}

	// If currently inside an occurrence, return that one.
	if s, e, ok := windowOccurrenceContaining(w, from); ok {
		return s, e, true
	}

	loc, err := time.LoadLocation(w.Timezone)
	if err != nil {
		loc = time.UTC
	}
	startLocal := w.StartsAt.In(loc)
	probe := from
	if probe.Before(w.StartsAt) {
		probe = w.StartsAt
	}

	for i := 0; i < 400; i++ {
		localProbe := probe.In(loc)
		var candidateLocal time.Time
		switch w.Recurrence {
		case models.RecurrenceDaily:
			candidateLocal = time.Date(localProbe.Year(), localProbe.Month(), localProbe.Day(),
				startLocal.Hour(), startLocal.Minute(), startLocal.Second(), startLocal.Nanosecond(), loc)
			if candidateLocal.UTC().Before(probe) {
				candidateLocal = candidateLocal.AddDate(0, 0, 1)
			}
		case models.RecurrenceWeekly:
			candidateLocal = time.Date(localProbe.Year(), localProbe.Month(), localProbe.Day(),
				startLocal.Hour(), startLocal.Minute(), startLocal.Second(), startLocal.Nanosecond(), loc)
			for candidateLocal.Weekday() != startLocal.Weekday() || candidateLocal.UTC().Before(probe) {
				candidateLocal = candidateLocal.AddDate(0, 0, 1)
				if candidateLocal.Sub(localProbe) > 14*24*time.Hour {
					break
				}
			}
		case models.RecurrenceMonthly:
			day := startLocal.Day()
			y, m := localProbe.Year(), localProbe.Month()
			candidateLocal = clampMonthDay(y, m, day, startLocal, loc)
			if candidateLocal.UTC().Before(probe) {
				if m == 12 {
					y++
					m = 1
				} else {
					m++
				}
				candidateLocal = clampMonthDay(y, m, day, startLocal, loc)
			}
		default:
			return time.Time{}, time.Time{}, false
		}

		occStart := candidateLocal.UTC()
		if occStart.Before(w.StartsAt) {
			probe = w.StartsAt
			continue
		}
		if w.RecurrenceUntil != nil && !occStart.Before(*w.RecurrenceUntil) {
			return time.Time{}, time.Time{}, false
		}
		return occStart, occStart.Add(duration), true
	}
	return time.Time{}, time.Time{}, false
}

// IsCheckInMaintenanceWindow reports whether any enabled window covers the check at now.
func (s *Store) IsCheckInMaintenanceWindow(ctx context.Context, checkID int64, now time.Time) (bool, error) {
	windows, err := s.listEnabledMaintenanceWindows(ctx)
	if err != nil {
		return false, err
	}
	return checkCoveredByMaintenanceWindows(windows, checkID, now), nil
}

// checkCoveredByMaintenanceWindows reports coverage using a preloaded window list (no DB I/O).
func checkCoveredByMaintenanceWindows(windows []models.MaintenanceWindow, checkID int64, now time.Time) bool {
	now = now.UTC()
	for _, w := range windows {
		if !WindowIsActive(w, now) {
			continue
		}
		if len(w.CheckIDs) == 0 {
			return true
		}
		for _, id := range w.CheckIDs {
			if id == checkID {
				return true
			}
		}
	}
	return false
}

func (s *Store) listEnabledMaintenanceWindows(ctx context.Context) ([]models.MaintenanceWindow, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT id, title, description, starts_at, ends_at, timezone, recurrence,
		       recurrence_until, enabled, created_at
		FROM maintenance_windows
		WHERE enabled = 1
		ORDER BY starts_at ASC, id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.MaintenanceWindow
	for rows.Next() {
		w, err := scanMaintenanceWindow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	windowIDs := make([]int64, len(out))
	for i := range out {
		windowIDs[i] = out[i].ID
	}
	byWindow, err := s.maintenanceWindowCheckIDsByWindowIDs(ctx, windowIDs)
	if err != nil {
		return nil, err
	}
	for i := range out {
		ids := byWindow[out[i].ID]
		if ids == nil {
			ids = []int64{}
		}
		out[i].CheckIDs = ids
	}
	return out, nil
}

// ListCheckIDsForMaintenanceReeval returns check IDs that may enter/leave maintenance
// due to scheduled windows (all covered checks + any currently in maintenance state).
func (s *Store) ListCheckIDsForMaintenanceReeval(ctx context.Context, now time.Time) ([]int64, error) {
	now = now.UTC()
	windows, err := s.listEnabledMaintenanceWindows(ctx)
	if err != nil {
		return nil, err
	}
	seen := map[int64]struct{}{}
	var out []int64
	add := func(id int64) {
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}

	globalWindow := false
	for _, w := range windows {
		// Include all checks linked to any enabled window so enter/leave is caught.
		if len(w.CheckIDs) == 0 {
			globalWindow = true
			continue
		}
		for _, id := range w.CheckIDs {
			add(id)
		}
	}
	if globalWindow {
		rows, err := s.DB.QueryContext(ctx, `SELECT id FROM checks`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				return nil, err
			}
			add(id)
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}

	// Checks currently showing maintenance (window ended or mute cleared).
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM checks WHERE state = ?`, models.StateMaintenance)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		add(id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func publicMaintenance(windows []models.MaintenanceWindow, checks []models.Check, now, rangeStart, rangeEnd time.Time) (scheduled, past []models.PublicMaintenanceWindow) {
	return publicMaintenanceOccurrences(windows, checks, now, rangeStart, rangeEnd, true, false)
}

func publicMaintenanceOccurrences(windows []models.MaintenanceWindow, checks []models.Check, now, rangeStart, rangeEnd time.Time, includeScheduled, byCompletion bool) (scheduled, past []models.PublicMaintenanceWindow) {
	if len(checks) == 0 {
		return nil, nil
	}
	checkIDs := make([]int64, 0, len(checks))
	checkSet := make(map[int64]struct{}, len(checks))
	checkNames := make(map[int64]string, len(checks))
	for _, check := range checks {
		checkIDs = append(checkIDs, check.ID)
		checkSet[check.ID] = struct{}{}
		checkNames[check.ID] = check.Name
	}
	horizon := now.Add(14 * 24 * time.Hour)
	for _, window := range windows {
		affected := intersectCheckIDs(window.CheckIDs, checkSet, checkIDs)
		if len(affected) == 0 {
			continue
		}
		entry := models.PublicMaintenanceWindow{
			ID:          window.ID,
			Title:       window.Title,
			Description: window.Description,
			Timezone:    window.Timezone,
			Recurrence:  window.Recurrence,
			CheckIDs:    affected,
		}
		for _, id := range affected {
			entry.CheckNames = append(entry.CheckNames, checkNames[id])
		}

		if includeScheduled {
			if start, end, ok := NextOccurrence(window, now); ok && !start.After(horizon) {
				upcoming := entry
				upcoming.StartsAt, upcoming.EndsAt = start, end
				upcoming.Active = !start.After(now)
				scheduled = append(scheduled, upcoming)
			}
		}
		cursor := rangeStart
		occurrenceWindow := window
		duration := window.EndsAt.Sub(window.StartsAt)
		if byCompletion {
			cursor = rangeStart.Add(-duration)
			occurrenceWindow.EndsAt = window.StartsAt.Add(time.Nanosecond)
		}
		for cursor.Before(rangeEnd) {
			start, next, ok := NextOccurrence(occurrenceWindow, cursor)
			end := start.Add(duration)
			if !ok || !start.Before(rangeEnd) || end.After(now) || !next.After(cursor) {
				break
			}
			cursor = next
			if byCompletion && !end.Before(rangeEnd) {
				break
			}
			completed := entry
			completed.StartsAt, completed.EndsAt = start, end
			past = append(past, completed)
		}
	}
	sort.SliceStable(scheduled, func(left, right int) bool {
		return scheduled[left].StartsAt.Before(scheduled[right].StartsAt)
	})
	sort.SliceStable(past, func(left, right int) bool {
		return past[left].EndsAt.After(past[right].EndsAt)
	})
	return scheduled, past
}

// intersectCheckIDs returns status-page checks affected by the window.
func intersectCheckIDs(windowChecks []int64, statusSet map[int64]struct{}, statusCheckIDs []int64) []int64 {
	if len(windowChecks) == 0 {
		out := make([]int64, len(statusCheckIDs))
		copy(out, statusCheckIDs)
		return out
	}
	var out []int64
	for _, id := range windowChecks {
		if _, ok := statusSet[id]; ok {
			out = append(out, id)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
