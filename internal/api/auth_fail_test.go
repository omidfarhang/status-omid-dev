package api_test

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/omidfarhang/status-omid-dev/internal/config"
)

func TestLoginAuthFailLog(t *testing.T) {
	h := newTestServer(t)
	_ = bootstrapAdmin(t, h)

	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/login", bytes.NewBufferString(
		`{"username":"admin","password":"definitely-wrong"}`,
	))
	req.RemoteAddr = "203.0.113.50:54321"
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}

	out := buf.String()
	if !strings.Contains(out, "auth_fail ip=203.0.113.50 path=/api/login reason=password") {
		t.Fatalf("expected auth_fail log line, got %q", out)
	}
	if strings.Contains(out, "admin") {
		t.Fatalf("auth_fail must not include username: %q", out)
	}
}

func TestSetupTokenAuthFailLog(t *testing.T) {
	h, _ := newTestServerWithCfg(t, config.Config{SetupToken: "bootstrap-secret"})

	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/setup", bytes.NewBufferString(
		`{"username":"admin","password":"password1234","setup_token":"wrong"}`,
	))
	req.RemoteAddr = "198.51.100.10:9999"
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}

	out := buf.String()
	if !strings.Contains(out, "auth_fail ip=198.51.100.10 path=/api/setup reason=setup_token") {
		t.Fatalf("expected auth_fail log line, got %q", out)
	}
}
