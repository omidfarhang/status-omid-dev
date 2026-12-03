package auth_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/auth"
	"github.com/omidfarhang/status-omid-dev/internal/db"
	"github.com/pquerna/otp/totp"
)

func TestTOTPEnrollmentAndLoginGate(t *testing.T) {
	ctx := context.Background()
	sqlDB, err := db.Open("sqlite://" + filepath.Join(t.TempDir(), "mfa.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	store := &auth.Store{DB: sqlDB, SessionTTL: time.Hour}
	user, err := store.BootstrapAdmin(ctx, "admin", "password123")
	if err != nil {
		t.Fatalf("bootstrap: %v", err)
	}

	has, err := store.UserHasMFA(ctx, user.ID)
	if err != nil || has {
		t.Fatalf("expected no MFA, has=%v err=%v", has, err)
	}

	begin, err := store.BeginTOTPEnrollment(ctx, user)
	if err != nil {
		t.Fatalf("begin totp: %v", err)
	}
	if begin.Secret == "" || begin.QRDataURL == "" {
		t.Fatalf("expected secret and qr, got %#v", begin)
	}

	code, err := totp.GenerateCode(begin.Secret, time.Now().UTC())
	if err != nil {
		t.Fatalf("generate code: %v", err)
	}
	codes, err := store.ConfirmTOTPEnrollment(ctx, user.ID, code)
	if err != nil {
		t.Fatalf("confirm totp: %v", err)
	}
	if len(codes) != 10 {
		t.Fatalf("expected 10 recovery codes, got %d", len(codes))
	}

	has, err = store.UserHasMFA(ctx, user.ID)
	if err != nil || !has {
		t.Fatalf("expected MFA enabled, has=%v err=%v", has, err)
	}
	methods, err := store.MFAMethodsForUser(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(methods) != 1 || methods[0] != "totp" {
		t.Fatalf("methods = %#v", methods)
	}

	live, err := totp.GenerateCode(begin.Secret, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.VerifyTOTPCode(ctx, user.ID, live); err != nil {
		t.Fatalf("verify live code: %v", err)
	}
	if err := store.ConsumeRecoveryCode(ctx, user.ID, codes[0]); err != nil {
		t.Fatalf("consume recovery: %v", err)
	}
	if err := store.ConsumeRecoveryCode(ctx, user.ID, codes[0]); err == nil {
		t.Fatal("expected reused recovery code to fail")
	}

	pending, err := store.CreateMFAPending(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	got, err := store.PeekMFAPending(ctx, pending)
	if err != nil || got.ID != user.ID {
		t.Fatalf("peek pending: user=%v err=%v", got, err)
	}
	got, err = store.ConsumeMFAPending(ctx, pending)
	if err != nil || got.ID != user.ID {
		t.Fatalf("consume pending: user=%v err=%v", got, err)
	}
	if _, err := store.PeekMFAPending(ctx, pending); err != auth.ErrUnauthorized {
		t.Fatalf("expected unauthorized after consume, got %v", err)
	}

	if err := store.DisableTOTP(ctx, user.ID); err != nil {
		t.Fatal(err)
	}
	has, err = store.UserHasMFA(ctx, user.ID)
	if err != nil || has {
		t.Fatalf("expected MFA cleared, has=%v err=%v", has, err)
	}
}

func TestWebAuthnConfigFromPublicURL(t *testing.T) {
	wa, err := auth.NewWebAuthn("https://status.example.com")
	if err != nil {
		t.Fatal(err)
	}
	if wa.Config.RPID != "status.example.com" {
		t.Fatalf("RPID = %q", wa.Config.RPID)
	}
	if len(wa.Config.RPOrigins) != 1 || wa.Config.RPOrigins[0] != "https://status.example.com" {
		t.Fatalf("origins = %#v", wa.Config.RPOrigins)
	}
}
