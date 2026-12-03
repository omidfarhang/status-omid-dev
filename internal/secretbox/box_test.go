package secretbox_test

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/omidfarhang/status-omid-dev/internal/secretbox"
)

func TestSealOpenRoundTrip(t *testing.T) {
	kek := make([]byte, 32)
	if _, err := rand.Read(kek); err != nil {
		t.Fatal(err)
	}
	box, err := secretbox.New(kek)
	if err != nil {
		t.Fatal(err)
	}

	plain := "JBSWY3DPEHPK3PXP"
	sealed, err := box.Seal(plain)
	if err != nil {
		t.Fatal(err)
	}
	if !secretbox.IsSealed(sealed) {
		t.Fatalf("expected sealed prefix, got %q", sealed)
	}
	if strings.Contains(sealed, plain) {
		t.Fatal("plaintext leaked into ciphertext")
	}
	got, err := box.Open(sealed)
	if err != nil {
		t.Fatal(err)
	}
	if got != plain {
		t.Fatalf("got %q want %q", got, plain)
	}

	// Distinct envelopes for the same plaintext (random DEK/nonces).
	sealed2, err := box.Seal(plain)
	if err != nil {
		t.Fatal(err)
	}
	if sealed == sealed2 {
		t.Fatal("expected non-deterministic seal")
	}
}

func TestOpenLegacyPlaintext(t *testing.T) {
	kek := make([]byte, 32)
	_, _ = rand.Read(kek)
	box, err := secretbox.New(kek)
	if err != nil {
		t.Fatal(err)
	}
	got, err := box.Open("legacy-plain-token")
	if err != nil || got != "legacy-plain-token" {
		t.Fatalf("got %q err=%v", got, err)
	}
}

func TestDisabledPassthrough(t *testing.T) {
	box, err := secretbox.NewFromEnv("")
	if err != nil {
		t.Fatal(err)
	}
	if box.Enabled() {
		t.Fatal("expected disabled")
	}
	out, err := box.Seal("plain")
	if err != nil || out != "plain" {
		t.Fatalf("seal = %q err=%v", out, err)
	}
	if _, err := box.Open("enc1:deadbeef"); err != secretbox.ErrDisabled {
		t.Fatalf("expected ErrDisabled, got %v", err)
	}
}

func TestWrongKeyFails(t *testing.T) {
	k1 := make([]byte, 32)
	k2 := make([]byte, 32)
	_, _ = rand.Read(k1)
	_, _ = rand.Read(k2)
	b1, _ := secretbox.New(k1)
	b2, _ := secretbox.New(k2)
	sealed, err := b1.Seal("secret")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b2.Open(sealed); err != secretbox.ErrInvalidCiphertext {
		t.Fatalf("expected ErrInvalidCiphertext, got %v", err)
	}
}

func TestParseKeyFormats(t *testing.T) {
	raw := make([]byte, 32)
	for i := range raw {
		raw[i] = byte(i)
	}
	cases := []string{
		base64.StdEncoding.EncodeToString(raw),
		base64.RawStdEncoding.EncodeToString(raw),
		base64.URLEncoding.EncodeToString(raw),
		base64.RawURLEncoding.EncodeToString(raw),
		hex.EncodeToString(raw),
	}
	for _, c := range cases {
		got, err := secretbox.ParseKey(c)
		if err != nil {
			t.Fatalf("ParseKey(%q): %v", c, err)
		}
		if len(got) != 32 {
			t.Fatalf("len=%d", len(got))
		}
		for i := range raw {
			if got[i] != raw[i] {
				t.Fatalf("mismatch at %d for %q", i, c)
			}
		}
	}
	if _, err := secretbox.ParseKey("too-short"); err == nil {
		t.Fatal("expected error")
	}
}
