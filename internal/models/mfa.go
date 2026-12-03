package models

import "time"

// MFA method identifiers returned during password login.
const (
	MFAMethodTOTP     = "totp"
	MFAMethodWebAuthn = "webauthn"
)

// TOTPStatus describes a user's authenticator-app enrollment.
type TOTPStatus struct {
	Enabled   bool      `json:"enabled"`
	CreatedAt time.Time `json:"created_at,omitempty"`
}

// WebAuthnCredentialMeta is a public description of a registered passkey.
type WebAuthnCredentialMeta struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

// MFAStatus is the account self-service 2FA overview.
type MFAStatus struct {
	Eligible            bool                     `json:"eligible"` // local password present
	TOTPEnabled         bool                     `json:"totp_enabled"`
	WebAuthnCredentials []WebAuthnCredentialMeta `json:"webauthn_credentials"`
	RecoveryCodesLeft   int                      `json:"recovery_codes_left"`
	Required            bool                     `json:"required"` // any second factor enrolled
}
