package api_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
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

func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	h, _ := newTestServerWithStore(t)
	return h
}

func newTestServerWithStore(t *testing.T) (http.Handler, *store.Store) {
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
	srv := &api.Server{
		Cfg: config.Config{
			CookieName:    "status_session",
			SessionTTL:    time.Hour,
			PublicURL:     "http://localhost:8080",
			RetentionDays: 30,
			DataDir:       dir,
		},
		DB:        sqlDB,
		Auth:      authStore,
		Store:     dataStore,
		Media:     mediaStore,
		Scheduler: eng,
	}
	return srv.NewRouter(), dataStore
}

func TestSetupLoginMeFlow(t *testing.T) {
	h := newTestServer(t)

	// Fresh install needs setup.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("me status = %d", rec.Code)
	}
	var me map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &me)
	if me["needs_setup"] != true {
		t.Fatalf("expected needs_setup, got %#v", me)
	}

	// Bootstrap.
	body := bytes.NewBufferString(`{"username":"admin","password":"password123"}`)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/setup", body)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup status = %d body=%s", rec.Code, rec.Body.String())
	}
	cookie := firstCookie(rec, "status_session")
	if cookie == "" {
		t.Fatal("expected session cookie after setup")
	}

	// Authed me.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req.AddCookie(&http.Cookie{Name: "status_session", Value: cookie})
	h.ServeHTTP(rec, req)
	_ = json.Unmarshal(rec.Body.Bytes(), &me)
	if me["authenticated"] != true {
		t.Fatalf("expected authenticated, got %#v", me)
	}

	// Protected settings.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/settings", nil)
	req.AddCookie(&http.Cookie{Name: "status_session", Value: cookie})
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("settings status = %d", rec.Code)
	}

	// Unauthed settings rejected.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/settings", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	// Logout then me unauthenticated.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/logout", nil)
	req.AddCookie(&http.Cookie{Name: "status_session", Value: cookie})
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("logout status = %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req.AddCookie(&http.Cookie{Name: "status_session", Value: cookie})
	h.ServeHTTP(rec, req)
	_ = json.Unmarshal(rec.Body.Bytes(), &me)
	if me["authenticated"] != false {
		t.Fatalf("expected logged out, got %#v", me)
	}

	// Login again.
	body = bytes.NewBufferString(`{"username":"admin","password":"password123"}`)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/login", body)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login status = %d body=%s", rec.Code, rec.Body.String())
	}
}

func firstCookie(rec *httptest.ResponseRecorder, name string) string {
	for _, c := range rec.Result().Cookies() {
		if c.Name == name {
			return c.Value
		}
	}
	return ""
}
