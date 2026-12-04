package auth_test

import (
	"strings"
	"testing"

	"github.com/omidfarhang/status-omid-dev/internal/auth"
)

func TestValidatePasswordPolicy(t *testing.T) {
	tests := []struct {
		name    string
		pw      string
		wantErr bool
	}{
		{name: "ok", pw: "password1234", wantErr: false},
		{name: "short", pw: "pass123", wantErr: true},
		{name: "eleven", pw: "password123", wantErr: true}, // 11 runes — below MinPasswordLen
		{name: "no digit", pw: "passwordonly", wantErr: true},
		{name: "no letter", pw: "123456789012", wantErr: true},
		{name: "empty", pw: "", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := auth.ValidatePasswordPolicy(tt.pw)
			if tt.wantErr && err == nil {
				t.Fatalf("expected error for %q", tt.pw)
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("unexpected error for %q: %v", tt.pw, err)
			}
		})
	}

	ok72 := strings.Repeat("a", 71) + "1"
	if len(ok72) != 72 {
		t.Fatalf("fixture len = %d", len(ok72))
	}
	if err := auth.ValidatePasswordPolicy(ok72); err != nil {
		t.Fatalf("72-byte password: %v", err)
	}
	if err := auth.ValidatePasswordPolicy(ok72 + "x"); err == nil {
		t.Fatal("expected error for 73-byte password")
	}
}

func TestHashPasswordRejectsWeak(t *testing.T) {
	if _, err := auth.HashPassword("short1"); err == nil {
		t.Fatal("expected reject")
	}
	hash, err := auth.HashPassword("password1234")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if !auth.CheckPassword(hash, "password1234") {
		t.Fatal("check failed")
	}
}
