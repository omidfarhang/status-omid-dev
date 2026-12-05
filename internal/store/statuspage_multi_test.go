package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/db"
	"github.com/omidfarhang/status-omid-dev/internal/models"
)

func TestMultiStatusPagesSlugHostAndDefault(t *testing.T) {
	sqlDB, err := db.Open("sqlite://" + filepath.Join(t.TempDir(), "sp.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	st := &Store{DB: sqlDB}
	ctx := context.Background()

	def, err := st.GetDefaultStatusPage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if def.Slug != "default" || !def.IsDefault {
		t.Fatalf("default page = %#v", def)
	}

	second, err := st.CreateStatusPage(ctx, StatusPageWriteInput{
		Slug:       "api",
		Title:      "API Status",
		Blurb:      "API only",
		CustomHost: "status-api.example.com",
		LogoURL:    "https://cdn.example.com/logo.png",
		FaviconURL: "https://cdn.example.com/favicon.ico",
		CheckIDs:   []int64{},
		Settings:   models.DefaultStatusPageSettings(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if second.Slug != "api" || second.IsDefault || second.CustomHost != "status-api.example.com" {
		t.Fatalf("second = %#v", second)
	}

	bySlug, err := st.GetStatusPageBySlug(ctx, "API")
	if err != nil || bySlug.ID != second.ID {
		t.Fatalf("by slug: %#v err=%v", bySlug, err)
	}
	byHost, err := st.GetStatusPageByHost(ctx, "STATUS-API.example.com:443")
	if err != nil || byHost.ID != second.ID {
		t.Fatalf("by host: %#v err=%v", byHost, err)
	}

	pub, err := st.PublicStatusWithOpts(ctx, time.Now().UTC(), PublicStatusOpts{Slug: "api"})
	if err != nil {
		t.Fatal(err)
	}
	if pub.Title != "API Status" || pub.Slug != "api" || pub.LogoURL == "" {
		t.Fatalf("public by slug = %#v", pub)
	}

	pubHost, err := st.PublicStatusWithOpts(ctx, time.Now().UTC(), PublicStatusOpts{Host: "status-api.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if pubHost.ID != second.ID {
		t.Fatalf("public by host id=%d want %d", pubHost.ID, second.ID)
	}

	pubDef, err := st.PublicStatusWithOpts(ctx, time.Now().UTC(), PublicStatusOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if pubDef.Slug != "default" {
		t.Fatalf("default public slug=%q", pubDef.Slug)
	}

	if _, err := st.CreateStatusPage(ctx, StatusPageWriteInput{
		Slug:     "api",
		Title:    "Dup",
		Settings: models.DefaultStatusPageSettings(),
	}); err != ErrStatusPageSlugTaken {
		t.Fatalf("expected slug taken, got %v", err)
	}
	if _, err := st.CreateStatusPage(ctx, StatusPageWriteInput{
		Slug:       "other",
		Title:      "Other",
		CustomHost: "status-api.example.com",
		Settings:   models.DefaultStatusPageSettings(),
	}); err != ErrStatusPageHostTaken {
		t.Fatalf("expected host taken, got %v", err)
	}

	if err := st.DeleteStatusPage(ctx, def.ID); err != ErrStatusPageLastDefault {
		t.Fatalf("delete default: %v", err)
	}

	promoted, err := st.UpdateStatusPage(ctx, second.ID, StatusPageWriteInput{
		Slug:       second.Slug,
		Title:      second.Title,
		Blurb:      second.Blurb,
		IsDefault:  true,
		CustomHost: second.CustomHost,
		LogoURL:    second.LogoURL,
		FaviconURL: second.FaviconURL,
		CheckIDs:   second.CheckIDs,
		Settings:   second.Settings,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !promoted.IsDefault {
		t.Fatal("expected promoted default")
	}
	old, err := st.GetStatusPage(ctx, def.ID)
	if err != nil {
		t.Fatal(err)
	}
	if old.IsDefault {
		t.Fatal("old default should be cleared")
	}
	if err := st.DeleteStatusPage(ctx, def.ID); err != nil {
		t.Fatal(err)
	}
	list, _, err := st.ListStatusPages(ctx, ListStatusPagesFilter{})
	if err != nil || len(list) != 1 {
		t.Fatalf("list after delete = %#v err=%v", list, err)
	}
}

func TestNormalizeStatusPageHost(t *testing.T) {
	if got := NormalizeStatusPageHost("Example.COM:8443"); got != "example.com" {
		t.Fatalf("got %q", got)
	}
	if got := NormalizeStatusPageHost("a.example.com, b.example.com"); got != "a.example.com" {
		t.Fatalf("got %q", got)
	}
}
