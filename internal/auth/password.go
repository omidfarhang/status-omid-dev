package auth

import (
	"context"
	"fmt"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

const (
	bcryptCost = bcrypt.DefaultCost

	// MinPasswordLen is the minimum accepted password length (runes).
	MinPasswordLen = 12
	// MaxPasswordBytes is bcrypt's effective input limit.
	MaxPasswordBytes = 72
)

// ValidatePasswordPolicy checks length and basic composition rules.
// Passwords must be at least MinPasswordLen characters, at most MaxPasswordBytes
// bytes, and include at least one letter and one digit.
func ValidatePasswordPolicy(password string) error {
	if password == "" {
		return fmt.Errorf("password is required")
	}
	n := utf8.RuneCountInString(password)
	if n < MinPasswordLen {
		return fmt.Errorf("password must be at least %d characters and include a letter and a number", MinPasswordLen)
	}
	if len(password) > MaxPasswordBytes {
		return fmt.Errorf("password must be at most %d bytes", MaxPasswordBytes)
	}
	var hasLetter, hasDigit bool
	for _, r := range password {
		switch {
		case unicode.IsLetter(r):
			hasLetter = true
		case unicode.IsDigit(r):
			hasDigit = true
		}
		if hasLetter && hasDigit {
			break
		}
	}
	if !hasLetter || !hasDigit {
		return fmt.Errorf("password must be at least %d characters and include a letter and a number", MinPasswordLen)
	}
	return nil
}

// HashPassword returns a bcrypt hash of the password after policy validation.
func HashPassword(password string) (string, error) {
	if err := ValidatePasswordPolicy(password); err != nil {
		return "", err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

// CheckPassword compares a plaintext password with a bcrypt hash.
func CheckPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// UpdatePassword sets a new password hash for the user.
func (s *Store) UpdatePassword(ctx context.Context, userID int64, passwordHash string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE users SET password_hash = ? WHERE id = ?`, passwordHash, userID)
	return err
}
