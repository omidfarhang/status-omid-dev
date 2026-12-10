package store_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/omidfarhang/status-omid-dev/internal/auth"
	"github.com/omidfarhang/status-omid-dev/internal/db"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

func TestResolveAgentStatusPageBrandingAndBump(t *testing.T) {
	sqlDB, err := db.Open("sqlite://" + filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	ctx := context.Background()
	if err := auth.EnsureLocalAgent(ctx, sqlDB); err != nil {
		t.Fatal(err)
	}
	st := &store.Store{DB: sqlDB, PublicURL: "http://main.example:8080"}

	_, err = sqlDB.ExecContext(ctx, `
		INSERT INTO settings (key, value) VALUES
			('brand_name', 'Main Brand'),
			('logo_url', '/media/logo.png'),
			('favicon_url', '/media/favicon.ico'),
			('public_url', 'https://status.example.com')
		ON CONFLICT(key) DO UPDATE SET value = excluded.value
	`)
	if err != nil {
		t.Fatal(err)
	}

	localID, err := st.LocalAgentID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	before, err := st.GetAgent(ctx, localID)
	if err != nil {
		t.Fatal(err)
	}

	_, err = st.UpdateAgentStatusPageConfig(ctx, localID, models.AgentStatusPageConfig{
		Enabled:    false,
		ListenAddr: "127.0.0.1:8090",
		Title:      "Edge",
		Blurb:      "",
		CheckIDs:   []int64{},
	})
	if err != nil {
		t.Fatal(err)
	}

	snap, err := st.AgentConfigSnapshot(ctx, localID)
	if err != nil {
		t.Fatal(err)
	}
	if snap.StatusPage.BrandName != "Main Brand" {
		t.Fatalf("brand=%q", snap.StatusPage.BrandName)
	}
	if snap.StatusPage.LogoURL != "https://status.example.com/media/logo.png" {
		t.Fatalf("logo=%q", snap.StatusPage.LogoURL)
	}
	if snap.StatusPage.FaviconURL != "https://status.example.com/media/favicon.ico" {
		t.Fatalf("favicon=%q", snap.StatusPage.FaviconURL)
	}
	if snap.StatusPage.MainPublicURL != "https://status.example.com" {
		t.Fatalf("main public URL=%q", snap.StatusPage.MainPublicURL)
	}

	// Override one field; others still inherit.
	_, err = st.UpdateAgentStatusPageConfig(ctx, localID, models.AgentStatusPageConfig{
		Enabled:    false,
		ListenAddr: "127.0.0.1:8090",
		Title:      "Edge",
		BrandName:  "Edge Brand",
		LogoURL:    "https://cdn.example.com/edge.png",
		CheckIDs:   []int64{},
	})
	if err != nil {
		t.Fatal(err)
	}
	snap, err = st.AgentConfigSnapshot(ctx, localID)
	if err != nil {
		t.Fatal(err)
	}
	if snap.StatusPage.BrandName != "Edge Brand" {
		t.Fatalf("override brand=%q", snap.StatusPage.BrandName)
	}
	if snap.StatusPage.LogoURL != "https://cdn.example.com/edge.png" {
		t.Fatalf("override logo=%q", snap.StatusPage.LogoURL)
	}
	if snap.StatusPage.FaviconURL != "https://status.example.com/media/favicon.ico" {
		t.Fatalf("inherited favicon=%q", snap.StatusPage.FaviconURL)
	}
	if _, err := sqlDB.ExecContext(ctx, "DELETE FROM settings WHERE key = 'public_url'"); err != nil {
		t.Fatal(err)
	}
	snap, err = st.AgentConfigSnapshot(ctx, localID)
	if err != nil {
		t.Fatal(err)
	}
	if snap.StatusPage.MainPublicURL != st.PublicURL {
		t.Fatalf("fallback main public URL=%q", snap.StatusPage.MainPublicURL)
	}

	mid, err := st.GetAgent(ctx, localID)
	if err != nil {
		t.Fatal(err)
	}

	if err := st.BumpAllAgentConfigVersions(ctx); err != nil {
		t.Fatal(err)
	}
	after, err := st.GetAgent(ctx, localID)
	if err != nil {
		t.Fatal(err)
	}
	if after.ConfigVersion != mid.ConfigVersion+1 {
		t.Fatalf("bump: mid=%d after=%d (start was %d)", mid.ConfigVersion, after.ConfigVersion, before.ConfigVersion)
	}
}
