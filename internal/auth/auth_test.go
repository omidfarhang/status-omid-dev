package auth_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/auth"
	"github.com/omidfarhang/status-omid-dev/internal/db"
)

func TestBootstrapAndSession(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	sqlDB, err := db.Open("sqlite://" + filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	store := &auth.Store{DB: sqlDB, SessionTTL: time.Hour}

	needs, err := store.NeedsSetup(ctx)
	if err != nil || !needs {
		t.Fatalf("expected needs setup, got needs=%v err=%v", needs, err)
	}

	user, err := store.BootstrapAdmin(ctx, "admin", "password123")
	if err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	if user.Username != "admin" {
		t.Fatalf("username = %q", user.Username)
	}

	needs, err = store.NeedsSetup(ctx)
	if err != nil || needs {
		t.Fatalf("expected setup complete, needs=%v err=%v", needs, err)
	}

	if _, err := store.BootstrapAdmin(ctx, "other", "password123"); err == nil {
		t.Fatal("expected second bootstrap to fail")
	}

	var agentCount int
	if err := sqlDB.QueryRow(`SELECT COUNT(*) FROM agents WHERE slug = 'local'`).Scan(&agentCount); err != nil {
		t.Fatalf("count local agent: %v", err)
	}
	if agentCount != 1 {
		t.Fatalf("local agent count = %d", agentCount)
	}

	token, _, err := store.CreateSession(ctx, user.ID)
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	got, err := store.UserFromToken(ctx, token)
	if err != nil {
		t.Fatalf("user from token: %v", err)
	}
	if got.ID != user.ID {
		t.Fatalf("session user id = %d want %d", got.ID, user.ID)
	}

	if err := store.DeleteSessionByToken(ctx, token); err != nil {
		t.Fatalf("delete session: %v", err)
	}
	if _, err := store.UserFromToken(ctx, token); err != auth.ErrUnauthorized {
		t.Fatalf("expected unauthorized after delete, got %v", err)
	}
}

func TestPasswordHash(t *testing.T) {
	hash, err := auth.HashPassword("password123")
	if err != nil {
		t.Fatal(err)
	}
	if !auth.CheckPassword(hash, "password123") {
		t.Fatal("password should match")
	}
	if auth.CheckPassword(hash, "wrong") {
		t.Fatal("wrong password should not match")
	}
}
