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

const userSelectCols = `id, username, COALESCE(password_hash, ''), theme, timezone, role, email, display_name, auth_provider, COALESCE(external_subject, ''), disabled, created_at`

func scanUser(scanner interface {
	Scan(dest ...any) error
}) (*models.User, error) {
	var u models.User
	var created string
	var disabled int
	var external string
	err := scanner.Scan(
		&u.ID, &u.Username, &u.PasswordHash, &u.Theme, &u.Timezone, &u.Role, &u.Email, &u.DisplayName,
		&u.AuthProvider, &external, &disabled, &created,
	)
	if err != nil {
		return nil, err
	}
	u.ExternalSubject = external
	u.Disabled = disabled != 0
	u.HasPassword = u.PasswordHash != ""
	if u.Role == "" {
		u.Role = models.RoleAdmin
	}
	if u.AuthProvider == "" {
		u.AuthProvider = models.AuthProviderLocal
	}
	u.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	if u.CreatedAt.IsZero() {
		u.CreatedAt, _ = time.Parse(time.RFC3339, created)
	}
	return &u, nil
}

// GetUserByID loads a user by id.
func (s *Store) GetUserByID(ctx context.Context, id int64) (*models.User, error) {
	row := s.DB.QueryRowContext(ctx,
		`SELECT `+userSelectCols+` FROM users WHERE id = ?`, id,
	)
	u, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	_ = s.attachTeamIDs(ctx, u)
	_ = s.attachMFAFlags(ctx, u)
	return u, nil
}

// GetUserByUsername loads a user by username (case-insensitive).
func (s *Store) GetUserByUsername(ctx context.Context, username string) (*models.User, error) {
	row := s.DB.QueryRowContext(ctx,
		`SELECT `+userSelectCols+` FROM users WHERE lower(username) = lower(?)`,
		username,
	)
	u, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	_ = s.attachTeamIDs(ctx, u)
	return u, nil
}

// GetUserByExternalSubject loads a user linked to an SSO identity.
func (s *Store) GetUserByExternalSubject(ctx context.Context, provider, subject string) (*models.User, error) {
	row := s.DB.QueryRowContext(ctx,
		`SELECT `+userSelectCols+` FROM users WHERE auth_provider = ? AND external_subject = ?`,
		provider, subject,
	)
	u, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	_ = s.attachTeamIDs(ctx, u)
	return u, nil
}

// ListUsers returns all users ordered by username.
// ListUsersFilter pages the users list.
type ListUsersFilter struct {
	Limit  int
	Offset int
}

func (s *Store) ListUsers(ctx context.Context, f ListUsersFilter) ([]models.User, int, error) {
	if f.Offset < 0 {
		f.Offset = 0
	}
	if f.Limit < 0 {
		f.Limit = 0
	}
	if f.Limit > 200 {
		f.Limit = 200
	}
	var total int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&total); err != nil {
		return nil, 0, err
	}
	q := `SELECT ` + userSelectCols + ` FROM users ORDER BY lower(username)`
	args := []any{}
	if f.Limit > 0 {
		q += ` LIMIT ? OFFSET ?`
		args = append(args, f.Limit, f.Offset)
	}
	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []models.User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *u)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if out == nil {
		out = []models.User{}
	}
	for i := range out {
		_ = s.attachTeamIDs(ctx, &out[i])
		_ = s.attachMFAFlags(ctx, &out[i])
	}
	return out, total, nil
}

// CreateUserInput is used when an admin creates a local account.
type CreateUserInput struct {
	Username     string
	Password     string
	Role         string
	Email        string
	DisplayName  string
	AuthProvider string
	ExternalSub  string
	Theme        string
}

// CreateUser inserts a user (local or SSO-provisioned).
func (s *Store) CreateUser(ctx context.Context, in CreateUserInput) (*models.User, error) {
	username := strings.TrimSpace(in.Username)
	if username == "" {
		return nil, fmt.Errorf("username is required")
	}
	role := strings.TrimSpace(in.Role)
	if role == "" {
		role = models.RoleViewer
	}
	if role != models.RoleAdmin && role != models.RoleViewer {
		return nil, fmt.Errorf("role must be admin or viewer")
	}
	provider := in.AuthProvider
	if provider == "" {
		provider = models.AuthProviderLocal
	}
	theme := in.Theme
	if theme == "" {
		theme = "system"
	}

	var passwordHash string
	if provider == models.AuthProviderLocal {
		if in.Password == "" {
			return nil, fmt.Errorf("password is required for local users")
		}
		hash, err := HashPassword(in.Password)
		if err != nil {
			return nil, err
		}
		passwordHash = hash
	} else if in.Password != "" {
		hash, err := HashPassword(in.Password)
		if err != nil {
			return nil, err
		}
		passwordHash = hash
	}

	var external any
	if strings.TrimSpace(in.ExternalSub) != "" {
		external = strings.TrimSpace(in.ExternalSub)
	}

	id, err := s.DB.ExecInsertID(ctx, `
		INSERT INTO users (username, password_hash, theme, role, email, display_name, auth_provider, external_subject, disabled)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0)
	`, username, passwordHash, theme, role,
		strings.TrimSpace(in.Email), strings.TrimSpace(in.DisplayName),
		provider, external,
	)
	if err != nil {
		return nil, err
	}
	return s.GetUserByID(ctx, id)
}

// UpdateUserInput patches mutable user fields.
type UpdateUserInput struct {
	Username    *string
	Role        *string
	Email       *string
	DisplayName *string
	Disabled    *bool
	Theme       *string
	Password    *string // optional password reset (admin)
}

// EmailTakenByOther reports whether another user already has this email (case-insensitive).
// Empty email is never considered taken.
func (s *Store) EmailTakenByOther(ctx context.Context, email string, excludeUserID int64) (bool, error) {
	email = strings.TrimSpace(email)
	if email == "" {
		return false, nil
	}
	var id int64
	err := s.DB.QueryRowContext(ctx, `
		SELECT id FROM users WHERE lower(email) = lower(?) AND id != ? LIMIT 1
	`, email, excludeUserID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// UpdateUser applies admin edits to a user.
func (s *Store) UpdateUser(ctx context.Context, id int64, in UpdateUserInput) (*models.User, error) {
	u, err := s.GetUserByID(ctx, id)
	if err != nil {
		return nil, err
	}

	username := u.Username
	if in.Username != nil {
		username = strings.TrimSpace(*in.Username)
		if username == "" {
			return nil, fmt.Errorf("username is required")
		}
	}
	role := u.Role
	if in.Role != nil {
		role = strings.TrimSpace(*in.Role)
		if role != models.RoleAdmin && role != models.RoleViewer {
			return nil, fmt.Errorf("role must be admin or viewer")
		}
	}
	email := u.Email
	if in.Email != nil {
		email = strings.TrimSpace(*in.Email)
	}
	display := u.DisplayName
	if in.DisplayName != nil {
		display = strings.TrimSpace(*in.DisplayName)
	}
	disabled := 0
	if u.Disabled {
		disabled = 1
	}
	if in.Disabled != nil {
		if *in.Disabled {
			disabled = 1
		} else {
			disabled = 0
		}
	}
	theme := u.Theme
	if in.Theme != nil {
		theme = strings.TrimSpace(*in.Theme)
		switch theme {
		case "light", "dark", "system":
		default:
			return nil, fmt.Errorf("theme must be light, dark, or system")
		}
	}

	passwordHash := u.PasswordHash
	if in.Password != nil && *in.Password != "" {
		hash, err := HashPassword(*in.Password)
		if err != nil {
			return nil, err
		}
		passwordHash = hash
	}

	// Prevent disabling or demoting the last active admin.
	if u.Role == models.RoleAdmin && (role != models.RoleAdmin || disabled == 1) {
		n, err := s.countActiveAdmins(ctx)
		if err != nil {
			return nil, err
		}
		if n <= 1 {
			return nil, fmt.Errorf("cannot remove the last active admin")
		}
	}

	_, err = s.DB.ExecContext(ctx, `
		UPDATE users SET username = ?, role = ?, email = ?, display_name = ?, disabled = ?, theme = ?, password_hash = ?
		WHERE id = ?
	`, username, role, email, display, disabled, theme, passwordHash, id)
	if err != nil {
		return nil, err
	}
	return s.GetUserByID(ctx, id)
}

// DeleteUser removes a user and their sessions.
func (s *Store) DeleteUser(ctx context.Context, id int64) error {
	u, err := s.GetUserByID(ctx, id)
	if err != nil {
		return err
	}
	if u.Role == models.RoleAdmin && !u.Disabled {
		n, err := s.countActiveAdmins(ctx)
		if err != nil {
			return err
		}
		if n <= 1 {
			return fmt.Errorf("cannot delete the last active admin")
		}
	}
	_, err = s.DB.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id)
	return err
}

func (s *Store) countActiveAdmins(ctx context.Context) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM users WHERE role = ? AND disabled = 0
	`, models.RoleAdmin).Scan(&n)
	return n, err
}

func (s *Store) attachTeamIDs(ctx context.Context, u *models.User) error {
	rows, err := s.DB.QueryContext(ctx, `SELECT team_id FROM team_members WHERE user_id = ? ORDER BY team_id`, u.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}
	u.TeamIDs = ids
	return rows.Err()
}

func (s *Store) attachMFAFlags(ctx context.Context, u *models.User) error {
	totpOn, err := s.TOTPEnabled(ctx, u.ID)
	if err != nil {
		return err
	}
	u.TotpEnabled = totpOn
	n, err := s.CountWebAuthnCredentials(ctx, u.ID)
	if err != nil {
		return err
	}
	u.PasskeyCount = n
	return nil
}

// FindOrCreateSSOUser links or provisions a user from an SSO identity.
// emailVerified must be true to link an existing local account by email or to
// persist/refresh the email claim (OIDC email_verified; SAML assertions are trusted).
func (s *Store) FindOrCreateSSOUser(ctx context.Context, provider, subject, username, email, displayName, defaultRole string, emailVerified bool) (*models.User, error) {
	if subject == "" {
		return nil, fmt.Errorf("external subject is required")
	}
	trustedEmail := ""
	if emailVerified {
		trustedEmail = strings.TrimSpace(email)
	}
	u, err := s.GetUserByExternalSubject(ctx, provider, subject)
	if err == nil {
		if u.Disabled {
			return nil, fmt.Errorf("account is disabled")
		}
		// Refresh profile fields from IdP when present; email only when verified.
		_, _ = s.DB.ExecContext(ctx, `
			UPDATE users SET email = CASE WHEN ? != '' THEN ? ELSE email END,
			                 display_name = CASE WHEN ? != '' THEN ? ELSE display_name END
			WHERE id = ?
		`, trustedEmail, trustedEmail, displayName, displayName, u.ID)
		return s.GetUserByID(ctx, u.ID)
	}
	if !errors.Is(err, ErrNotFound) {
		return nil, err
	}

	// Prefer matching an existing local user by verified email when unique.
	if trustedEmail != "" {
		var existingID int64
		qerr := s.DB.QueryRowContext(ctx, `
			SELECT id FROM users WHERE lower(email) = lower(?) AND (external_subject IS NULL OR external_subject = '')
			LIMIT 1
		`, trustedEmail).Scan(&existingID)
		if qerr == nil {
			_, err := s.DB.ExecContext(ctx, `
				UPDATE users SET auth_provider = ?, external_subject = ?,
				                 email = ?, display_name = CASE WHEN ? != '' THEN ? ELSE display_name END
				WHERE id = ?
			`, provider, subject, trustedEmail, displayName, displayName, existingID)
			if err != nil {
				return nil, err
			}
			return s.GetUserByID(ctx, existingID)
		}
		if !errors.Is(qerr, sql.ErrNoRows) {
			return nil, qerr
		}
	}

	base := strings.TrimSpace(username)
	if base == "" {
		if trustedEmail != "" {
			base = strings.Split(trustedEmail, "@")[0]
		} else if strings.TrimSpace(email) != "" {
			// Unverified email may still suggest a username for a new JIT user.
			base = strings.Split(email, "@")[0]
		} else {
			base = provider + "-" + subject
		}
	}
	base = sanitizeUsername(base)
	candidate := base
	for i := 0; i < 50; i++ {
		_, err := s.GetUserByUsername(ctx, candidate)
		if errors.Is(err, ErrNotFound) {
			break
		}
		if err != nil {
			return nil, err
		}
		candidate = fmt.Sprintf("%s-%d", base, i+2)
	}

	role := defaultRole
	if role != models.RoleAdmin && role != models.RoleViewer {
		role = models.RoleViewer
	}

	return s.CreateUser(ctx, CreateUserInput{
		Username:     candidate,
		Role:         role,
		Email:        trustedEmail,
		DisplayName:  displayName,
		AuthProvider: provider,
		ExternalSub:  subject,
	})
}

func sanitizeUsername(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
		}
	}
	out := b.String()
	if out == "" {
		return "user"
	}
	if len(out) > 64 {
		out = out[:64]
	}
	return out
}
