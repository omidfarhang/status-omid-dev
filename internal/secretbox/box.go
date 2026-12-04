// Package secretbox envelope-encrypts small secrets at rest (TOTP seeds, agent dial
// tokens, SSO credentials, alert channel secrets).
//
// Format (version 1):
//
//	enc1:<base64url( wrapNonce || wrappedDEK || dataNonce || ciphertext )>
//
// A random 32-byte DEK encrypts the plaintext with AES-256-GCM. The DEK is itself
// wrapped with the operator-supplied KEK (also AES-256-GCM). Values without the
// enc1: prefix are treated as legacy plaintext so existing rows keep working until
// re-sealed.
package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

const (
	prefixV1     = "enc1:"
	keySize      = 32
	nonceSize    = 12
	gcmTagSize   = 16
	wrappedDEKSz = keySize + gcmTagSize
)

var (
	// ErrDisabled is returned when opening ciphertext without a configured KEK.
	ErrDisabled = errors.New("secrets encryption key is not configured")
	// ErrInvalidCiphertext is returned when a sealed blob cannot be decrypted.
	ErrInvalidCiphertext = errors.New("invalid sealed secret")
	// ErrInvalidKey is returned when SECRETS_ENCRYPTION_KEY cannot be parsed.
	ErrInvalidKey = errors.New("invalid secrets encryption key")
)

// Box wraps/unwraps secrets with a KEK. A nil or disabled Box stores plaintext.
type Box struct {
	kek     [keySize]byte
	enabled bool
}

// New returns an enabled Box for a 32-byte KEK.
func New(kek []byte) (*Box, error) {
	if len(kek) != keySize {
		return nil, fmt.Errorf("%w: need %d bytes, got %d", ErrInvalidKey, keySize, len(kek))
	}
	b := &Box{enabled: true}
	copy(b.kek[:], kek)
	return b, nil
}

// NewFromEnv parses a key string (base64 or hex) and builds a Box.
// Empty input yields a disabled Box that passes plaintext through.
func NewFromEnv(raw string) (*Box, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return &Box{}, nil
	}
	kek, err := ParseKey(raw)
	if err != nil {
		return nil, err
	}
	return New(kek)
}

// ParseKey accepts a 32-byte key as standard/URL-safe base64 or 64-char hex.
func ParseKey(raw string) ([]byte, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("%w: empty", ErrInvalidKey)
	}
	if len(raw) == hex.EncodedLen(keySize) {
		out, err := hex.DecodeString(raw)
		if err != nil {
			return nil, fmt.Errorf("%w: hex: %v", ErrInvalidKey, err)
		}
		return out, nil
	}
	for _, enc := range []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	} {
		out, err := enc.DecodeString(raw)
		if err != nil {
			continue
		}
		if len(out) == keySize {
			return out, nil
		}
	}
	return nil, fmt.Errorf("%w: expected 32-byte key as base64 or 64-char hex", ErrInvalidKey)
}

// Enabled reports whether Seal will encrypt.
func (b *Box) Enabled() bool {
	return b != nil && b.enabled
}

// IsSealed reports whether value looks like an envelope blob.
func IsSealed(value string) bool {
	return strings.HasPrefix(value, prefixV1)
}

// Seal envelope-encrypts plaintext. When the Box is disabled, plaintext is returned unchanged.
func (b *Box) Seal(plaintext string) (string, error) {
	if !b.Enabled() {
		return plaintext, nil
	}
	if plaintext == "" {
		return "", nil
	}

	dek := make([]byte, keySize)
	if _, err := rand.Read(dek); err != nil {
		return "", err
	}

	wrapNonce := make([]byte, nonceSize)
	if _, err := rand.Read(wrapNonce); err != nil {
		return "", err
	}
	kekGCM, err := newGCM(b.kek[:])
	if err != nil {
		return "", err
	}
	wrappedDEK := kekGCM.Seal(nil, wrapNonce, dek, nil)

	dataNonce := make([]byte, nonceSize)
	if _, err := rand.Read(dataNonce); err != nil {
		return "", err
	}
	dekGCM, err := newGCM(dek)
	if err != nil {
		return "", err
	}
	ciphertext := dekGCM.Seal(nil, dataNonce, []byte(plaintext), nil)

	blob := make([]byte, 0, nonceSize+len(wrappedDEK)+nonceSize+len(ciphertext))
	blob = append(blob, wrapNonce...)
	blob = append(blob, wrappedDEK...)
	blob = append(blob, dataNonce...)
	blob = append(blob, ciphertext...)

	return prefixV1 + base64.RawURLEncoding.EncodeToString(blob), nil
}

// Open decrypts a sealed value, or returns legacy plaintext unchanged.
func (b *Box) Open(stored string) (string, error) {
	if stored == "" {
		return "", nil
	}
	if !IsSealed(stored) {
		return stored, nil
	}
	if !b.Enabled() {
		return "", ErrDisabled
	}

	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(stored, prefixV1))
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidCiphertext, err)
	}
	minLen := nonceSize + wrappedDEKSz + nonceSize + gcmTagSize
	if len(raw) < minLen {
		return "", ErrInvalidCiphertext
	}

	wrapNonce := raw[:nonceSize]
	wrappedDEK := raw[nonceSize : nonceSize+wrappedDEKSz]
	dataNonce := raw[nonceSize+wrappedDEKSz : nonceSize+wrappedDEKSz+nonceSize]
	ciphertext := raw[nonceSize+wrappedDEKSz+nonceSize:]

	kekGCM, err := newGCM(b.kek[:])
	if err != nil {
		return "", err
	}
	dek, err := kekGCM.Open(nil, wrapNonce, wrappedDEK, nil)
	if err != nil {
		return "", ErrInvalidCiphertext
	}
	if len(dek) != keySize {
		return "", ErrInvalidCiphertext
	}

	dekGCM, err := newGCM(dek)
	if err != nil {
		return "", err
	}
	plain, err := dekGCM.Open(nil, dataNonce, ciphertext, nil)
	if err != nil {
		return "", ErrInvalidCiphertext
	}
	return string(plain), nil
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
