package api_test

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLoginAccountLockout(t *testing.T) {
	h := newTestServer(t)
	_ = bootstrapAdmin(t, h)

	// 5 failed attempts lock the account (per-username), independent of IP.
	for i := 0; i < 5; i++ {
		body := bytes.NewBufferString(`{"username":"admin","password":"wrong-password"}`)
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/login", body)
		req.RemoteAddr = fmt.Sprintf("198.51.100.%d:12345", i+1)
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: status = %d body=%s", i+1, rec.Code, rec.Body.String())
		}
	}

	body := bytes.NewBufferString(`{"username":"admin","password":"password1234"}`)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/login", body)
	req.RemoteAddr = "198.51.100.99:12345"
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected lockout 429, got %d body=%s", rec.Code, rec.Body.String())
	}
}
