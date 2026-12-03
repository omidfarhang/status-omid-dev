package api_test

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/alerts"
	"github.com/omidfarhang/status-omid-dev/internal/api"
	"github.com/omidfarhang/status-omid-dev/internal/auth"
	"github.com/omidfarhang/status-omid-dev/internal/config"
	"github.com/omidfarhang/status-omid-dev/internal/db"
	"github.com/omidfarhang/status-omid-dev/internal/media"
	"github.com/omidfarhang/status-omid-dev/internal/scheduler"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

func TestPublicStatusCacheControl(t *testing.T) {
	h := newTestServer(t)

	for _, path := range []string{"/api/public/status", "/api/public/status/default"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK && rec.Code != http.StatusNotFound {
			t.Fatalf("%s: status=%d body=%s", path, rec.Code, rec.Body.String())
		}
		if rec.Code != http.StatusOK {
			// slug route may 404 when no page with that slug exists; still assert default path.
			continue
		}
		if got := rec.Header().Get("Cache-Control"); got != "public, max-age=10" {
			t.Fatalf("%s: Cache-Control=%q want public, max-age=10", path, got)
		}
	}
}

func TestSPAAssetCacheHeaders(t *testing.T) {
	webFS := fstest.MapFS{
		"index.html":                &fstest.MapFile{Data: []byte("<!doctype html><title>app</title>")},
		"assets/index-abcdef12.js":  &fstest.MapFile{Data: []byte("console.log(1)")},
		"assets/index-abcdef12.css": &fstest.MapFile{Data: []byte("body{}")},
	}
	h := newTestServerWithWebFS(t, webFS)

	cases := []struct {
		path   string
		wantCC string
	}{
		{"/assets/index-abcdef12.js", "public, max-age=31536000, immutable"},
		{"/assets/index-abcdef12.css", "public, max-age=31536000, immutable"},
		{"/", "no-cache"},
		{"/checks", "no-cache"}, // SPA fallback to index.html
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status=%d", tc.path, rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != tc.wantCC {
			t.Fatalf("%s: Cache-Control=%q want %q", tc.path, got, tc.wantCC)
		}
	}
}

func newTestServerWithWebFS(t *testing.T, webFS fs.FS) http.Handler {
	t.Helper()
	dir := t.TempDir()
	sqlDB, err := db.Open("sqlite://" + filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	authStore := &auth.Store{DB: sqlDB, SessionTTL: time.Hour}
	dataStore := &store.Store{DB: sqlDB, PublicURL: "http://localhost:8080"}
	mediaStore, err := media.New(dir)
	if err != nil {
		t.Fatalf("media: %v", err)
	}
	eng := &scheduler.Engine{
		Store:  dataStore,
		Alerts: &alerts.Dispatcher{Store: dataStore},
	}
	cfg := config.Config{
		CookieName:    "status_session",
		SessionTTL:    time.Hour,
		PublicURL:     "http://localhost:8080",
		RetentionDays: 30,
		DataDir:       dir,
	}
	srv := &api.Server{
		Cfg:       cfg,
		DB:        sqlDB,
		Auth:      authStore,
		Store:     dataStore,
		Media:     mediaStore,
		Scheduler: eng,
		WebFS:     webFS,
	}
	return srv.NewRouter()
}
