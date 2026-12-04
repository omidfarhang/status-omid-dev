package auth_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/auth"
	"github.com/omidfarhang/status-omid-dev/internal/db"
	"github.com/omidfarhang/status-omid-dev/internal/models"
)

func TestOIDCLoginStateRoundTripAcrossStores(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	sqlDB, err := db.Open("sqlite://" + filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	// Two managers sharing one DB mimics HA replicas.
	a := &auth.Store{DB: sqlDB, SessionTTL: time.Hour}
	b := &auth.Store{DB: sqlDB, SessionTTL: time.Hour}

	expires := time.Now().UTC().Add(10 * time.Minute)
	if err := a.PutOIDCLoginState(ctx, "state-1", "nonce-1", expires); err != nil {
		t.Fatalf("put: %v", err)
	}
	nonce, err := b.ConsumeOIDCLoginState(ctx, "state-1")
	if err != nil {
		t.Fatalf("consume on peer: %v", err)
	}
	if nonce != "nonce-1" {
		t.Fatalf("nonce = %q", nonce)
	}
	if _, err := a.ConsumeOIDCLoginState(ctx, "state-1"); err != auth.ErrNotFound {
		t.Fatalf("expected ErrNotFound after consume, got %v", err)
	}
}

func TestOIDCLoginStateExpired(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	sqlDB, err := db.Open("sqlite://" + filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	st := &auth.Store{DB: sqlDB, SessionTTL: time.Hour}
	if err := st.PutOIDCLoginState(ctx, "stale", "n", time.Now().UTC().Add(-time.Minute)); err != nil {
		t.Fatalf("put: %v", err)
	}
	if _, err := st.ConsumeOIDCLoginState(ctx, "stale"); err != auth.ErrNotFound {
		t.Fatalf("expected ErrNotFound for expired state, got %v", err)
	}
	if err := st.DeleteExpiredOIDCLoginStates(ctx); err != nil {
		t.Fatalf("cleanup: %v", err)
	}
}

func TestFindOrCreateSSOUser_RequiresVerifiedEmailToLink(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	sqlDB, err := db.Open("sqlite://" + filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	st := &auth.Store{DB: sqlDB, SessionTTL: time.Hour}
	local, err := st.BootstrapAdmin(ctx, "admin", "password1234")
	if err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	_, err = sqlDB.ExecContext(ctx, `UPDATE users SET email = ? WHERE id = ?`, "admin@example.com", local.ID)
	if err != nil {
		t.Fatalf("set email: %v", err)
	}

	// Unverified email must not take over the local account.
	jit, err := st.FindOrCreateSSOUser(ctx, models.AuthProviderOIDC, "sub-attacker", "attacker", "admin@example.com", "Attacker", models.RoleViewer, false)
	if err != nil {
		t.Fatalf("jit unverified: %v", err)
	}
	if jit.ID == local.ID {
		t.Fatal("unverified email linked existing local account")
	}
	if jit.Email != "" {
		t.Fatalf("unverified email should not be stored, got %q", jit.Email)
	}
	localAgain, err := st.GetUserByID(ctx, local.ID)
	if err != nil {
		t.Fatalf("reload local: %v", err)
	}
	if localAgain.AuthProvider != models.AuthProviderLocal || localAgain.ExternalSubject != "" {
		t.Fatalf("local account was mutated: provider=%q subject=%q", localAgain.AuthProvider, localAgain.ExternalSubject)
	}

	// Verified email links the existing local account.
	linked, err := st.FindOrCreateSSOUser(ctx, models.AuthProviderOIDC, "sub-admin", "admin", "admin@example.com", "Admin", models.RoleViewer, true)
	if err != nil {
		t.Fatalf("link verified: %v", err)
	}
	if linked.ID != local.ID {
		t.Fatalf("expected link to local id %d, got %d", local.ID, linked.ID)
	}
	if linked.AuthProvider != models.AuthProviderOIDC || linked.ExternalSubject != "sub-admin" {
		t.Fatalf("link fields: provider=%q subject=%q", linked.AuthProvider, linked.ExternalSubject)
	}
}

func TestFindOrCreateSSOUser_VerifiedEmailRefresh(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	sqlDB, err := db.Open("sqlite://" + filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	st := &auth.Store{DB: sqlDB, SessionTTL: time.Hour}
	u, err := st.FindOrCreateSSOUser(ctx, models.AuthProviderOIDC, "sub-1", "alice", "alice@example.com", "Alice", models.RoleViewer, true)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if u.Email != "alice@example.com" {
		t.Fatalf("email = %q", u.Email)
	}

	// Unverified claim must not overwrite stored email.
	u2, err := st.FindOrCreateSSOUser(ctx, models.AuthProviderOIDC, "sub-1", "alice", "evil@example.com", "Alice", models.RoleViewer, false)
	if err != nil {
		t.Fatalf("refresh unverified: %v", err)
	}
	if u2.Email != "alice@example.com" {
		t.Fatalf("email overwritten without verification: %q", u2.Email)
	}

	u3, err := st.FindOrCreateSSOUser(ctx, models.AuthProviderOIDC, "sub-1", "alice", "alice@new.example", "Alice", models.RoleViewer, true)
	if err != nil {
		t.Fatalf("refresh verified: %v", err)
	}
	if u3.Email != "alice@new.example" {
		t.Fatalf("verified email not updated: %q", u3.Email)
	}
}
