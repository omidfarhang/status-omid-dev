package auth

import (
	"context"

	"github.com/omidfarhang/status-omid-dev/internal/models"
)

// UserHasMFA reports whether the user must complete a second factor after password login.
func (s *Store) UserHasMFA(ctx context.Context, userID int64) (bool, error) {
	totpOn, err := s.TOTPEnabled(ctx, userID)
	if err != nil {
		return false, err
	}
	if totpOn {
		return true, nil
	}
	n, err := s.CountWebAuthnCredentials(ctx, userID)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// MFAMethodsForUser returns the second-factor methods available at login.
func (s *Store) MFAMethodsForUser(ctx context.Context, userID int64) ([]string, error) {
	var methods []string
	totpOn, err := s.TOTPEnabled(ctx, userID)
	if err != nil {
		return nil, err
	}
	if totpOn {
		methods = append(methods, models.MFAMethodTOTP)
	}
	n, err := s.CountWebAuthnCredentials(ctx, userID)
	if err != nil {
		return nil, err
	}
	if n > 0 {
		methods = append(methods, models.MFAMethodWebAuthn)
	}
	return methods, nil
}

// GetMFAStatus builds the account self-service 2FA overview.
func (s *Store) GetMFAStatus(ctx context.Context, user *models.User) (*models.MFAStatus, error) {
	st := &models.MFAStatus{
		Eligible:            user != nil && user.PasswordHash != "",
		WebAuthnCredentials: []models.WebAuthnCredentialMeta{},
	}
	if user == nil {
		return st, nil
	}
	totpOn, err := s.TOTPEnabled(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	st.TOTPEnabled = totpOn
	creds, err := s.ListWebAuthnCredentialMeta(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	st.WebAuthnCredentials = creds
	left, err := s.CountUnusedRecoveryCodes(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	st.RecoveryCodesLeft = left
	st.Required = totpOn || len(creds) > 0
	return st, nil
}
