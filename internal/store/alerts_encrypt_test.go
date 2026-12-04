package store_test

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/omidfarhang/status-omid-dev/internal/db"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/secretbox"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

func TestAlertChannelSecretsEncryptedAtRest(t *testing.T) {
	sqlDB, err := db.Open("sqlite://" + filepath.Join(t.TempDir(), "alert-enc.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	ctx := context.Background()

	kek := make([]byte, 32)
	if _, err := rand.Read(kek); err != nil {
		t.Fatal(err)
	}
	box, err := secretbox.New(kek)
	if err != nil {
		t.Fatal(err)
	}
	st := &store.Store{DB: sqlDB, Secrets: box}

	smtpCfg, _ := json.Marshal(map[string]any{
		"host":     "smtp.example",
		"port":     587,
		"username": "alerts",
		"password": "smtp-password",
		"from":     "status@example",
		"to":       []string{"ops@example"},
	})
	smtp, err := st.CreateAlertChannel(ctx, store.CreateAlertChannelInput{
		Type:   models.AlertChannelSMTP,
		Name:   "email",
		Config: smtpCfg,
	})
	if err != nil {
		t.Fatal(err)
	}

	var smtpRaw string
	if err := sqlDB.QueryRow(`SELECT config_json FROM alert_channels WHERE id = ?`, smtp.ID).Scan(&smtpRaw); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(smtpRaw, "smtp-password") {
		t.Fatal("plaintext SMTP password in DB")
	}
	var smtpStored map[string]any
	if err := json.Unmarshal([]byte(smtpRaw), &smtpStored); err != nil {
		t.Fatal(err)
	}
	pw, _ := smtpStored["password"].(string)
	if !secretbox.IsSealed(pw) {
		t.Fatalf("expected sealed SMTP password, got %q", pw)
	}

	loadedSMTP, err := st.GetAlertChannel(ctx, smtp.ID)
	if err != nil {
		t.Fatal(err)
	}
	var opened map[string]any
	if err := json.Unmarshal([]byte(loadedSMTP.ConfigJSON), &opened); err != nil {
		t.Fatal(err)
	}
	if opened["password"] != "smtp-password" {
		t.Fatalf("opened password=%v", opened["password"])
	}

	whCfg, _ := json.Marshal(map[string]any{
		"url": "https://hooks.example/alert",
		"headers": map[string]string{
			"Authorization": "Bearer hook-token",
			"X-Custom":      "plain-ok",
		},
	})
	wh, err := st.CreateAlertChannel(ctx, store.CreateAlertChannelInput{
		Type:   models.AlertChannelWebhook,
		Name:   "hook",
		Config: whCfg,
	})
	if err != nil {
		t.Fatal(err)
	}
	var whRaw string
	if err := sqlDB.QueryRow(`SELECT config_json FROM alert_channels WHERE id = ?`, wh.ID).Scan(&whRaw); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(whRaw, "hook-token") {
		t.Fatal("plaintext webhook Authorization in DB")
	}
	if !strings.Contains(whRaw, "plain-ok") {
		t.Fatal("non-sensitive header should remain plaintext")
	}
	loadedWH, err := st.GetAlertChannel(ctx, wh.ID)
	if err != nil {
		t.Fatal(err)
	}
	var whOpened map[string]any
	if err := json.Unmarshal([]byte(loadedWH.ConfigJSON), &whOpened); err != nil {
		t.Fatal(err)
	}
	headers, _ := whOpened["headers"].(map[string]any)
	if headers["Authorization"] != "Bearer hook-token" {
		t.Fatalf("Authorization=%v", headers["Authorization"])
	}
	if headers["X-Custom"] != "plain-ok" {
		t.Fatalf("X-Custom=%v", headers["X-Custom"])
	}
}

func TestReencryptAlertChannelSecrets(t *testing.T) {
	sqlDB, err := db.Open("sqlite://" + filepath.Join(t.TempDir(), "alert-migrate.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	ctx := context.Background()

	plain := &store.Store{DB: sqlDB}
	cfg, _ := json.Marshal(map[string]any{
		"host":     "smtp.example",
		"password": "legacy-pass",
		"from":     "a@b.c",
		"to":       []string{"x@y.z"},
	})
	ch, err := plain.CreateAlertChannel(ctx, store.CreateAlertChannelInput{
		Type:   models.AlertChannelSMTP,
		Name:   "legacy",
		Config: cfg,
	})
	if err != nil {
		t.Fatal(err)
	}
	var before string
	if err := sqlDB.QueryRow(`SELECT config_json FROM alert_channels WHERE id = ?`, ch.ID).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(before, "legacy-pass") {
		t.Fatal("expected plaintext before migration")
	}

	kek := make([]byte, 32)
	_, _ = rand.Read(kek)
	box, _ := secretbox.New(kek)
	enc := &store.Store{DB: sqlDB, Secrets: box}
	n, err := enc.ReencryptAlertChannelSecrets(ctx)
	if err != nil || n != 1 {
		t.Fatalf("reencrypt n=%d err=%v", n, err)
	}
	var after string
	if err := sqlDB.QueryRow(`SELECT config_json FROM alert_channels WHERE id = ?`, ch.ID).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(after, "legacy-pass") {
		t.Fatal("plaintext still present after reencrypt")
	}
	loaded, err := enc.GetAlertChannel(ctx, ch.ID)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	_ = json.Unmarshal([]byte(loaded.ConfigJSON), &m)
	if m["password"] != "legacy-pass" {
		t.Fatalf("opened password=%v", m["password"])
	}
	n, err = enc.ReencryptAlertChannelSecrets(ctx)
	if err != nil || n != 0 {
		t.Fatalf("second pass n=%d err=%v", n, err)
	}
}
