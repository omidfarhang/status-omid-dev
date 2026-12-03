package store_test

import (
	"context"
	"crypto/rand"
	"path/filepath"
	"strings"
	"testing"

	"github.com/omidfarhang/status-omid-dev/internal/auth"
	"github.com/omidfarhang/status-omid-dev/internal/db"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/secretbox"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

func TestCreateAgentControlDirection(t *testing.T) {
	sqlDB, err := db.Open("sqlite://" + filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	ctx := context.Background()
	if err := auth.EnsureLocalAgent(ctx, sqlDB); err != nil {
		t.Fatal(err)
	}
	st := &store.Store{DB: sqlDB}

	if _, err := st.CreateAgent(ctx, store.CreateAgentInput{Name: "needs-addr"}); err == nil {
		t.Fatal("expected control_address required for default main_to_agent")
	}

	addr := "10.0.0.8:8091"
	a, err := st.CreateAgent(ctx, store.CreateAgentInput{
		Name:           "inbound",
		ControlAddress: &addr,
	})
	if err != nil {
		t.Fatal(err)
	}
	if a.ControlDirection != models.ControlDirectionMainToAgent {
		t.Fatalf("direction %q", a.ControlDirection)
	}
	if a.ControlAddress == nil || *a.ControlAddress != addr {
		t.Fatalf("control address %#v", a.ControlAddress)
	}
	if a.Token == "" {
		t.Fatal("expected token")
	}
	secret, err := st.GetAgentTokenSecret(ctx, a.ID)
	if err != nil || secret != a.Token {
		t.Fatalf("token_secret=%q err=%v", secret, err)
	}

	list, err := st.ListMainToAgentAgents(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != a.ID {
		t.Fatalf("list %#v", list)
	}

	out, err := st.CreateAgent(ctx, store.CreateAgentInput{
		Name:             "outbound",
		ControlDirection: models.ControlDirectionAgentToMain,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.ControlDirection != models.ControlDirectionAgentToMain {
		t.Fatalf("direction %q", out.ControlDirection)
	}

	_, err = st.UpdateAgent(ctx, out.ID, store.UpdateAgentInput{
		Name:             out.Name,
		LabelsJSON:       "{}",
		ControlDirection: models.ControlDirectionMainToAgent,
	})
	if err == nil {
		t.Fatal("expected control_address required when switching to main_to_agent")
	}
}

func TestAgentTokenSecretEncryptedAtRest(t *testing.T) {
	sqlDB, err := db.Open("sqlite://" + filepath.Join(t.TempDir(), "tok-enc.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	ctx := context.Background()
	if err := auth.EnsureLocalAgent(ctx, sqlDB); err != nil {
		t.Fatal(err)
	}

	kek := make([]byte, 32)
	if _, err := rand.Read(kek); err != nil {
		t.Fatal(err)
	}
	box, err := secretbox.New(kek)
	if err != nil {
		t.Fatal(err)
	}
	st := &store.Store{DB: sqlDB, Secrets: box}
	addr := "10.0.0.9:8091"
	a, err := st.CreateAgent(ctx, store.CreateAgentInput{
		Name:           "enc-agent",
		ControlAddress: &addr,
	})
	if err != nil {
		t.Fatal(err)
	}

	var stored string
	if err := sqlDB.QueryRow(`SELECT token_secret FROM agents WHERE id = ?`, a.ID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if !secretbox.IsSealed(stored) {
		t.Fatalf("expected sealed token_secret, got %q", stored)
	}
	if strings.Contains(stored, a.Token) {
		t.Fatal("plaintext token present in DB column")
	}
	secret, err := st.GetAgentTokenSecret(ctx, a.ID)
	if err != nil || secret != a.Token {
		t.Fatalf("GetAgentTokenSecret=%q err=%v want %q", secret, err, a.Token)
	}

	rotated, err := st.RotateAgentToken(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	secret, err = st.GetAgentTokenSecret(ctx, a.ID)
	if err != nil || secret != rotated.Token {
		t.Fatalf("after rotate secret=%q err=%v", secret, err)
	}
}

func TestReencryptAgentTokenSecrets(t *testing.T) {
	sqlDB, err := db.Open("sqlite://" + filepath.Join(t.TempDir(), "tok-migrate.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	ctx := context.Background()
	if err := auth.EnsureLocalAgent(ctx, sqlDB); err != nil {
		t.Fatal(err)
	}

	plain := &store.Store{DB: sqlDB}
	addr := "10.0.0.10:8091"
	a, err := plain.CreateAgent(ctx, store.CreateAgentInput{
		Name:           "legacy",
		ControlAddress: &addr,
	})
	if err != nil {
		t.Fatal(err)
	}
	var before string
	if err := sqlDB.QueryRow(`SELECT token_secret FROM agents WHERE id = ?`, a.ID).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if secretbox.IsSealed(before) || before != a.Token {
		t.Fatalf("expected plaintext token before migration, got %q", before)
	}

	kek := make([]byte, 32)
	_, _ = rand.Read(kek)
	box, _ := secretbox.New(kek)
	enc := &store.Store{DB: sqlDB, Secrets: box}
	n, err := enc.ReencryptAgentTokenSecrets(ctx)
	if err != nil || n != 1 {
		t.Fatalf("reencrypt n=%d err=%v", n, err)
	}
	secret, err := enc.GetAgentTokenSecret(ctx, a.ID)
	if err != nil || secret != a.Token {
		t.Fatalf("after migrate secret=%q err=%v", secret, err)
	}
	n, err = enc.ReencryptAgentTokenSecrets(ctx)
	if err != nil || n != 0 {
		t.Fatalf("second pass n=%d err=%v", n, err)
	}
}
