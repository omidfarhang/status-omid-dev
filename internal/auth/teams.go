package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
)

// ListTeamsFilter pages and optionally scopes teams to a membership set.
type ListTeamsFilter struct {
	Limit      int
	Offset     int
	OnlyIDs    []int64 // when non-nil, restrict to these team ids (viewer membership)
	RestrictID bool    // when true, OnlyIDs filter applies (even if empty → no teams)
}

func (s *Store) ListTeams(ctx context.Context, f ListTeamsFilter) ([]models.Team, int, error) {
	if f.Offset < 0 {
		f.Offset = 0
	}
	if f.Limit < 0 {
		f.Limit = 0
	}
	if f.Limit > 200 {
		f.Limit = 200
	}

	where := ` WHERE 1=1`
	args := []any{}
	if f.RestrictID {
		if len(f.OnlyIDs) == 0 {
			return []models.Team{}, 0, nil
		}
		placeholders := make([]string, len(f.OnlyIDs))
		for i, id := range f.OnlyIDs {
			placeholders[i] = "?"
			args = append(args, id)
		}
		where += ` AND id IN (` + strings.Join(placeholders, ",") + `)`
	}

	var total int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM teams`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	listArgs := append([]any{}, args...)
	q := `SELECT id, name, description, created_at FROM teams` + where + ` ORDER BY lower(name)`
	if f.Limit > 0 {
		q += ` LIMIT ? OFFSET ?`
		listArgs = append(listArgs, f.Limit, f.Offset)
	}
	rows, err := s.DB.QueryContext(ctx, q, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []models.Team
	for rows.Next() {
		t, err := scanTeam(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *t)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if out == nil {
		out = []models.Team{}
	}
	for i := range out {
		ids, err := s.teamMemberIDs(ctx, out[i].ID)
		if err != nil {
			return nil, 0, err
		}
		out[i].MemberIDs = ids
	}
	return out, total, nil
}

// GetTeam loads a team by id.
func (s *Store) GetTeam(ctx context.Context, id int64) (*models.Team, error) {
	row := s.DB.QueryRowContext(ctx, `
		SELECT id, name, description, created_at FROM teams WHERE id = ?
	`, id)
	t, err := scanTeam(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	ids, err := s.teamMemberIDs(ctx, id)
	if err != nil {
		return nil, err
	}
	t.MemberIDs = ids
	return t, nil
}

// CreateTeam inserts a team and optional initial members.
func (s *Store) CreateTeam(ctx context.Context, name, description string, memberIDs []int64) (*models.Team, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("name is required")
	}
	id, err := s.DB.ExecInsertID(ctx, `
		INSERT INTO teams (name, description) VALUES (?, ?)
	`, name, strings.TrimSpace(description))
	if err != nil {
		return nil, err
	}
	if err := s.SetTeamMembers(ctx, id, memberIDs); err != nil {
		_, _ = s.DB.ExecContext(ctx, `DELETE FROM teams WHERE id = ?`, id)
		return nil, err
	}
	return s.GetTeam(ctx, id)
}

// UpdateTeam renames/describes a team.
func (s *Store) UpdateTeam(ctx context.Context, id int64, name, description string) (*models.Team, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("name is required")
	}
	res, err := s.DB.ExecContext(ctx, `
		UPDATE teams SET name = ?, description = ? WHERE id = ?
	`, name, strings.TrimSpace(description), id)
	if err != nil {
		return nil, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return nil, ErrNotFound
	}
	return s.GetTeam(ctx, id)
}

// DeleteTeam removes a team (checks/agents team_id set null via FK).
func (s *Store) DeleteTeam(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM teams WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// SetTeamMembers replaces the membership set for a team.
func (s *Store) SetTeamMembers(ctx context.Context, teamID int64, memberIDs []int64) error {
	if _, err := s.GetTeam(ctx, teamID); err != nil {
		return err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `DELETE FROM team_members WHERE team_id = ?`, teamID); err != nil {
		return err
	}
	seen := map[int64]struct{}{}
	for _, uid := range memberIDs {
		if uid <= 0 {
			continue
		}
		if _, ok := seen[uid]; ok {
			continue
		}
		seen[uid] = struct{}{}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO team_members (team_id, user_id) VALUES (?, ?)
		`, teamID, uid); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// UserTeamIDs returns team ids for a user.
func (s *Store) UserTeamIDs(ctx context.Context, userID int64) ([]int64, error) {
	return s.teamMemberIDsByUser(ctx, userID)
}

// CanAccessTeam reports whether the user may see resources owned by teamID.
// Admins always can. Unowned resources (nil team) are visible to everyone authenticated.
func CanAccessTeam(u *models.User, teamID *int64) bool {
	if u == nil || u.Disabled {
		return false
	}
	if u.IsAdmin() {
		return true
	}
	if teamID == nil {
		return true
	}
	for _, id := range u.TeamIDs {
		if id == *teamID {
			return true
		}
	}
	return false
}

func (s *Store) teamMemberIDs(ctx context.Context, teamID int64) ([]int64, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT user_id FROM team_members WHERE team_id = ? ORDER BY user_id
	`, teamID)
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
	return ids, rows.Err()
}

func (s *Store) teamMemberIDsByUser(ctx context.Context, userID int64) ([]int64, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT team_id FROM team_members WHERE user_id = ? ORDER BY team_id
	`, userID)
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
	return ids, rows.Err()
}

func scanTeam(scanner interface {
	Scan(dest ...any) error
}) (*models.Team, error) {
	var t models.Team
	var created string
	if err := scanner.Scan(&t.ID, &t.Name, &t.Description, &created); err != nil {
		return nil, err
	}
	t.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	if t.CreatedAt.IsZero() {
		t.CreatedAt, _ = time.Parse(time.RFC3339, created)
	}
	return &t, nil
}
