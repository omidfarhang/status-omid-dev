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
	return newTestServerWithCfg(t, config.Config{})
}

func newTestServerWithCfg(t *testing.T, cfg config.Config) (http.Handler, *store.Store) {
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
	if cfg.CookieName == "" {
		cfg.CookieName = "status_session"
	}
	if cfg.SessionTTL == 0 {
		cfg.SessionTTL = time.Hour
	}
	if cfg.PublicURL == "" {
		cfg.PublicURL = "http://localhost:8080"
	}
	if cfg.RetentionDays == 0 {
		cfg.RetentionDays = 30
	}
	if cfg.DataDir == "" {
		cfg.DataDir = dir
	}
	srv := &api.Server{
		Cfg:       cfg,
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
	body := bytes.NewBufferString(`{"username":"admin","password":"password1234"}`)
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
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	_ = json.Unmarshal(rec.Body.Bytes(), &me)
	if me["authenticated"] != true {
		t.Fatalf("expected authenticated, got %#v", me)
	}

	// Protected settings.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/settings", nil)
	addSession(req, cookie)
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
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("logout status = %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/me", nil)
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	_ = json.Unmarshal(rec.Body.Bytes(), &me)
	if me["authenticated"] != false {
		t.Fatalf("expected logged out, got %#v", me)
	}

	// Login again.
	body = bytes.NewBufferString(`{"username":"admin","password":"password1234"}`)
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

type pageEnvelope[T any] struct {
	Items  []T `json:"items"`
	Total  int `json:"total"`
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
}

func decodePage[T any](t *testing.T, body []byte) pageEnvelope[T] {
	t.Helper()
	var page pageEnvelope[T]
	if err := json.Unmarshal(body, &page); err != nil {
		t.Fatalf("decode page: %v body=%s", err, body)
	}
	return page
}

const testCSRFToken = "test-csrf-token"

// addSession attaches a session cookie and a matching double-submit CSRF pair.
func addSession(req *http.Request, session string) {
	req.AddCookie(&http.Cookie{Name: "status_session", Value: session})
	req.AddCookie(&http.Cookie{Name: "status_csrf", Value: testCSRFToken})
	switch req.Method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		req.Header.Set("X-CSRF-Token", testCSRFToken)
	}
}

func TestSetupRequiresToken(t *testing.T) {
	h, _ := newTestServerWithCfg(t, config.Config{SetupToken: "bootstrap-secret"})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/setup", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("setup status = %d", rec.Code)
	}
	var status map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &status)
	if status["needs_setup"] != true || status["setup_token_required"] != true {
		t.Fatalf("status = %#v", status)
	}

	body := bytes.NewBufferString(`{"username":"admin","password":"password1234"}`)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/setup", body)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("setup without token status = %d body=%s", rec.Code, rec.Body.String())
	}

	body = bytes.NewBufferString(`{"username":"admin","password":"password1234","setup_token":"wrong"}`)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/setup", body)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("setup wrong token status = %d body=%s", rec.Code, rec.Body.String())
	}

	body = bytes.NewBufferString(`{"username":"admin","password":"password1234","setup_token":"bootstrap-secret"}`)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/setup", body)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup with token status = %d body=%s", rec.Code, rec.Body.String())
	}

	body = bytes.NewBufferString(`{"username":"other","password":"password1234","setup_token":"bootstrap-secret"}`)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/setup", body)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("second setup status = %d body=%s", rec.Code, rec.Body.String())
	}
}
