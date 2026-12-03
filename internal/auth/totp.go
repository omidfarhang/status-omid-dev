package auth

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/secretbox"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
	qrcode "github.com/skip2/go-qrcode"
)

const (
	totpIssuer         = "Status"
	recoveryCodeCount  = 10
	recoveryCodeBytes  = 5
)

// TOTPBeginResult is returned when starting authenticator enrollment.
type TOTPBeginResult struct {
	Secret     string `json:"secret"`
	OTPAuthURL string `json:"otpauth_url"`
	QRDataURL  string `json:"qr_data_url"`
}

// BeginTOTPEnrollment creates (or replaces) an unconfirmed TOTP secret for a password user.
func (s *Store) BeginTOTPEnrollment(ctx context.Context, user *models.User) (*TOTPBeginResult, error) {
	if user == nil || user.PasswordHash == "" {
		return nil, fmt.Errorf("local password required to enroll TOTP")
	}
	key, err := totp.Generate(totp.GenerateOpts{
		Issuer:      totpIssuer,
		AccountName: user.Username,
		Period:      30,
		Digits:      otp.DigitsSix,
		Algorithm:   otp.AlgorithmSHA1,
	})
	if err != nil {
		return nil, err
	}
	stored, err := s.secretsBox().Seal(key.Secret())
	if err != nil {
		return nil, err
	}
	_, err = s.DB.ExecContext(ctx, `
		INSERT INTO user_totp (user_id, secret, enabled)
		VALUES (?, ?, 0)
		ON CONFLICT(user_id) DO UPDATE SET secret = excluded.secret, enabled = 0
	`, user.ID, stored)
	if err != nil {
		// SQLite ON CONFLICT works; Postgres needs ON CONFLICT too — same syntax for PK.
		return nil, err
	}

	png, err := qrcode.Encode(key.URL(), qrcode.Medium, 200)
	if err != nil {
		return nil, err
	}
	return &TOTPBeginResult{
		Secret:     key.Secret(),
		OTPAuthURL: key.URL(),
		QRDataURL:  "data:image/png;base64," + base64.StdEncoding.EncodeToString(png),
	}, nil
}

// ConfirmTOTPEnrollment verifies a code against the pending secret and enables TOTP.
// Returns plaintext recovery codes (shown once).
func (s *Store) ConfirmTOTPEnrollment(ctx context.Context, userID int64, code string) ([]string, error) {
	secret, enabled, err := s.getTOTPRow(ctx, userID)
	if err != nil {
		return nil, err
	}
	if enabled {
		return nil, fmt.Errorf("TOTP is already enabled")
	}
	if secret == "" {
		return nil, fmt.Errorf("TOTP enrollment not started")
	}
	ok, err := totp.ValidateCustom(strings.TrimSpace(code), secret, time.Now().UTC(), totp.ValidateOpts{
		Period:    30,
		Skew:      1,
		Digits:    otp.DigitsSix,
		Algorithm: otp.AlgorithmSHA1,
	})
	if err != nil || !ok {
		return nil, fmt.Errorf("invalid authenticator code")
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE user_totp SET enabled = 1 WHERE user_id = ?`, userID)
	if err != nil {
		return nil, err
	}
	return s.ReplaceRecoveryCodes(ctx, userID)
}

// DisableTOTP turns off authenticator-app 2FA. Clears recovery codes when no passkeys remain.
func (s *Store) DisableTOTP(ctx context.Context, userID int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM user_totp WHERE user_id = ?`, userID)
	if err != nil {
		return err
	}
	return s.maybeClearRecoveryCodes(ctx, userID)
}

// VerifyTOTPCode checks a live authenticator code for an enabled enrollment.
func (s *Store) VerifyTOTPCode(ctx context.Context, userID int64, code string) error {
	secret, enabled, err := s.getTOTPRow(ctx, userID)
	if err != nil {
		return err
	}
	if !enabled || secret == "" {
		return fmt.Errorf("TOTP is not enabled")
	}
	ok, err := totp.ValidateCustom(strings.TrimSpace(code), secret, time.Now().UTC(), totp.ValidateOpts{
		Period:    30,
		Skew:      1,
		Digits:    otp.DigitsSix,
		Algorithm: otp.AlgorithmSHA1,
	})
	if err != nil || !ok {
		return fmt.Errorf("invalid authenticator code")
	}
	return nil
}

// TOTPEnabled reports whether the user has confirmed TOTP.
func (s *Store) TOTPEnabled(ctx context.Context, userID int64) (bool, error) {
	_, enabled, err := s.getTOTPRow(ctx, userID)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return enabled, err
}

func (s *Store) getTOTPRow(ctx context.Context, userID int64) (secret string, enabled bool, err error) {
	var stored string
	var en int
	err = s.DB.QueryRowContext(ctx,
		`SELECT secret, enabled FROM user_totp WHERE user_id = ?`, userID,
	).Scan(&stored, &en)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, ErrNotFound
	}
	if err != nil {
		return "", false, err
	}
	secret, err = s.secretsBox().Open(stored)
	if err != nil {
		return "", false, err
	}
	return secret, en != 0, nil
}

// ReencryptTOTPSecrets seals any plaintext TOTP seeds when a KEK is configured.
// Safe to call on every startup; returns the number of rows rewritten.
func (s *Store) ReencryptTOTPSecrets(ctx context.Context) (int, error) {
	box := s.secretsBox()
	if !box.Enabled() {
		return 0, nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT user_id, secret FROM user_totp`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	type row struct {
		userID int64
		secret string
	}
	var pending []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.userID, &r.secret); err != nil {
			return 0, err
		}
		if r.secret == "" || secretbox.IsSealed(r.secret) {
			continue
		}
		pending = append(pending, r)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	n := 0
	for _, r := range pending {
		sealed, err := box.Seal(r.secret)
		if err != nil {
			return n, err
		}
		res, err := s.DB.ExecContext(ctx, `
			UPDATE user_totp SET secret = ? WHERE user_id = ? AND secret = ?
		`, sealed, r.userID, r.secret)
		if err != nil {
			return n, err
		}
		affected, _ := res.RowsAffected()
		n += int(affected)
	}
	return n, nil
}

// ReplaceRecoveryCodes generates a fresh set of recovery codes (plaintext returned once).
func (s *Store) ReplaceRecoveryCodes(ctx context.Context, userID int64) ([]string, error) {
	codes := make([]string, 0, recoveryCodeCount)
	hashes := make([]string, 0, recoveryCodeCount)
	for i := 0; i < recoveryCodeCount; i++ {
		raw := make([]byte, recoveryCodeBytes)
		if _, err := rand.Read(raw); err != nil {
			return nil, err
		}
		code := strings.ToUpper(hex.EncodeToString(raw))
		// Format as XXXXX-XXXXX for readability.
		if len(code) == 10 {
			code = code[:5] + "-" + code[5:]
		}
		codes = append(codes, code)
		hashes = append(hashes, hashRecoveryCode(code))
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM user_recovery_codes WHERE user_id = ?`, userID); err != nil {
		return nil, err
	}
	for _, h := range hashes {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO user_recovery_codes (user_id, code_hash) VALUES (?, ?)
		`, userID, h); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return codes, nil
}

// ConsumeRecoveryCode marks a matching unused recovery code as used.
func (s *Store) ConsumeRecoveryCode(ctx context.Context, userID int64, code string) error {
	norm := normalizeRecoveryCode(code)
	if norm == "" {
		return fmt.Errorf("invalid recovery code")
	}
	want := hashRecoveryCode(norm)
	rows, err := s.DB.QueryContext(ctx, `
		SELECT id, code_hash FROM user_recovery_codes
		WHERE user_id = ? AND used_at IS NULL
	`, userID)
	if err != nil {
		return err
	}

	var matchID int64
	found := false
	for rows.Next() {
		var id int64
		var hash string
		if err := rows.Scan(&id, &hash); err != nil {
			_ = rows.Close()
			return err
		}
		if subtleConstantTimeEqual(hash, want) {
			matchID = id
			found = true
			// Keep scanning so timing does not leak which code matched.
		}
	}
	err = rows.Err()
	_ = rows.Close() // must close before Exec: SQLite allows only one open query (MaxOpenConns=1)
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("invalid recovery code")
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err = s.DB.ExecContext(ctx, `
		UPDATE user_recovery_codes SET used_at = ? WHERE id = ? AND used_at IS NULL
	`, now, matchID)
	return err
}

// CountUnusedRecoveryCodes returns remaining recovery codes for a user.
func (s *Store) CountUnusedRecoveryCodes(ctx context.Context, userID int64) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM user_recovery_codes WHERE user_id = ? AND used_at IS NULL
	`, userID).Scan(&n)
	return n, err
}

func (s *Store) maybeClearRecoveryCodes(ctx context.Context, userID int64) error {
	required, err := s.UserHasMFA(ctx, userID)
	if err != nil {
		return err
	}
	if required {
		return nil
	}
	_, err = s.DB.ExecContext(ctx, `DELETE FROM user_recovery_codes WHERE user_id = ?`, userID)
	return err
}

func hashRecoveryCode(code string) string {
	sum := sha256.Sum256([]byte(normalizeRecoveryCode(code)))
	return hex.EncodeToString(sum[:])
}

func normalizeRecoveryCode(code string) string {
	var b bytes.Buffer
	for _, r := range strings.ToUpper(strings.TrimSpace(code)) {
		if (r >= '0' && r <= '9') || (r >= 'A' && r <= 'F') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func subtleConstantTimeEqual(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	var v byte
	for i := 0; i < len(a); i++ {
		v |= a[i] ^ b[i]
	}
	return v == 0
}
