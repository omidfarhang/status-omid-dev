package auth

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"
	"github.com/omidfarhang/status-omid-dev/internal/models"
)

const (
	webauthnSessionTTL = 5 * time.Minute

	// WebAuthnPurposeRegister is ceremony storage purpose for passkey enrollment.
	WebAuthnPurposeRegister = "register"
	// WebAuthnPurposeLogin is ceremony storage purpose for MFA login.
	WebAuthnPurposeLogin = "login"
)

// WebAuthnUser adapts a Status user + credentials to the go-webauthn User interface.
type WebAuthnUser struct {
	User        *models.User
	Credentials []webauthn.Credential
}

func (u *WebAuthnUser) WebAuthnID() []byte {
	buf := make([]byte, 8)
	binary.BigEndian.PutUint64(buf, uint64(u.User.ID))
	return buf
}

func (u *WebAuthnUser) WebAuthnName() string {
	return u.User.Username
}

func (u *WebAuthnUser) WebAuthnDisplayName() string {
	if u.User.DisplayName != "" {
		return u.User.DisplayName
	}
	return u.User.Username
}

func (u *WebAuthnUser) WebAuthnCredentials() []webauthn.Credential {
	return u.Credentials
}

// NewWebAuthn builds a WebAuthn helper from the public URL.
func NewWebAuthn(publicURL string) (*webauthn.WebAuthn, error) {
	origin := strings.TrimRight(strings.TrimSpace(publicURL), "/")
	if origin == "" {
		origin = "http://localhost:8080"
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("invalid PUBLIC_URL for WebAuthn: %q", publicURL)
	}
	rpID := u.Hostname()
	if rpID == "" {
		return nil, fmt.Errorf("PUBLIC_URL missing host for WebAuthn")
	}
	return webauthn.New(&webauthn.Config{
		RPDisplayName: "Status",
		RPID:          rpID,
		RPOrigins:     []string{origin},
	})
}

// LoadWebAuthnUser loads a user with their stored credentials.
func (s *Store) LoadWebAuthnUser(ctx context.Context, userID int64) (*WebAuthnUser, error) {
	u, err := s.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	creds, err := s.listWebAuthnCredentials(ctx, userID)
	if err != nil {
		return nil, err
	}
	return &WebAuthnUser{User: u, Credentials: creds}, nil
}

func (s *Store) listWebAuthnCredentials(ctx context.Context, userID int64) ([]webauthn.Credential, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT credential_json FROM webauthn_credentials WHERE user_id = ? ORDER BY id
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []webauthn.Credential
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var c webauthn.Credential
		if err := json.Unmarshal([]byte(raw), &c); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ListWebAuthnCredentialMeta returns public passkey metadata for the account UI.
func (s *Store) ListWebAuthnCredentialMeta(ctx context.Context, userID int64) ([]models.WebAuthnCredentialMeta, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT id, name, created_at FROM webauthn_credentials WHERE user_id = ? ORDER BY id
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.WebAuthnCredentialMeta
	for rows.Next() {
		var m models.WebAuthnCredentialMeta
		var created string
		if err := rows.Scan(&m.ID, &m.Name, &created); err != nil {
			return nil, err
		}
		m.CreatedAt, _ = parseTime(created)
		out = append(out, m)
	}
	if out == nil {
		out = []models.WebAuthnCredentialMeta{}
	}
	return out, rows.Err()
}

// SaveWebAuthnCredential persists a newly registered credential.
func (s *Store) SaveWebAuthnCredential(ctx context.Context, userID int64, name string, cred *webauthn.Credential) (int64, error) {
	if cred == nil {
		return 0, fmt.Errorf("credential required")
	}
	raw, err := json.Marshal(cred)
	if err != nil {
		return 0, err
	}
	idB64 := base64.RawURLEncoding.EncodeToString(cred.ID)
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Passkey"
	}
	return s.DB.ExecInsertID(ctx, `
		INSERT INTO webauthn_credentials (user_id, credential_id_b64, name, credential_json)
		VALUES (?, ?, ?, ?)
	`, userID, idB64, name, string(raw))
}

// UpdateWebAuthnCredentialSignCount writes back authenticator state after login.
func (s *Store) UpdateWebAuthnCredentialSignCount(ctx context.Context, userID int64, cred *webauthn.Credential) error {
	if cred == nil {
		return nil
	}
	raw, err := json.Marshal(cred)
	if err != nil {
		return err
	}
	idB64 := base64.RawURLEncoding.EncodeToString(cred.ID)
	_, err = s.DB.ExecContext(ctx, `
		UPDATE webauthn_credentials SET credential_json = ? WHERE user_id = ? AND credential_id_b64 = ?
	`, string(raw), userID, idB64)
	return err
}

// DeleteWebAuthnCredential removes a passkey owned by the user.
func (s *Store) DeleteWebAuthnCredential(ctx context.Context, userID, credID int64) error {
	res, err := s.DB.ExecContext(ctx, `
		DELETE FROM webauthn_credentials WHERE id = ? AND user_id = ?
	`, credID, userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return s.maybeClearRecoveryCodes(ctx, userID)
}

// CountWebAuthnCredentials returns how many passkeys a user has.
func (s *Store) CountWebAuthnCredentials(ctx context.Context, userID int64) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM webauthn_credentials WHERE user_id = ?
	`, userID).Scan(&n)
	return n, err
}

// SaveWebAuthnSession stores ceremony session data for later finish.
func (s *Store) SaveWebAuthnSession(ctx context.Context, userID int64, purpose string, session *webauthn.SessionData) (sessionID string, err error) {
	if session == nil {
		return "", fmt.Errorf("session required")
	}
	raw, err := json.Marshal(session)
	if err != nil {
		return "", err
	}
	sessionID = uuid.NewString()
	expires := time.Now().UTC().Add(webauthnSessionTTL)
	_, err = s.DB.ExecContext(ctx, `
		INSERT INTO webauthn_sessions (id, user_id, purpose, data_json, expires_at)
		VALUES (?, ?, ?, ?, ?)
	`, sessionID, userID, purpose, string(raw), expires.Format(time.RFC3339Nano))
	if err != nil {
		return "", err
	}
	return sessionID, nil
}

// TakeWebAuthnSession loads and deletes a ceremony session.
func (s *Store) TakeWebAuthnSession(ctx context.Context, sessionID string, userID int64, purpose string) (*webauthn.SessionData, error) {
	if sessionID == "" {
		return nil, ErrUnauthorized
	}
	var raw, expiresStr string
	var rowUser int64
	var rowPurpose string
	err := s.DB.QueryRowContext(ctx, `
		SELECT user_id, purpose, data_json, expires_at FROM webauthn_sessions WHERE id = ?
	`, sessionID).Scan(&rowUser, &rowPurpose, &raw, &expiresStr)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrUnauthorized
	}
	if err != nil {
		return nil, err
	}
	_, _ = s.DB.ExecContext(ctx, `DELETE FROM webauthn_sessions WHERE id = ?`, sessionID)
	if rowUser != userID || rowPurpose != purpose {
		return nil, ErrUnauthorized
	}
	expires, err := parseTime(expiresStr)
	if err != nil || time.Now().UTC().After(expires) {
		return nil, ErrUnauthorized
	}
	var session webauthn.SessionData
	if err := json.Unmarshal([]byte(raw), &session); err != nil {
		return nil, err
	}
	return &session, nil
}

// DeleteExpiredWebAuthnSessions prunes stale ceremony rows.
func (s *Store) DeleteExpiredWebAuthnSessions(ctx context.Context) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.DB.ExecContext(ctx, `DELETE FROM webauthn_sessions WHERE expires_at < ?`, now)
	return err
}

// ParseCreationResponse parses a WebAuthn registration JSON body.
func ParseCreationResponse(body []byte) (*protocol.ParsedCredentialCreationData, error) {
	return protocol.ParseCredentialCreationResponseBytes(body)
}

// ParseAssertionResponse parses a WebAuthn assertion JSON body.
func ParseAssertionResponse(body []byte) (*protocol.ParsedCredentialAssertionData, error) {
	return protocol.ParseCredentialRequestResponseBytes(body)
}
