package api_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCSRFRequiredForAuthenticatedMutation(t *testing.T) {
	h := newTestServer(t)
	cookie := bootstrapAdmin(t, h)

	body := bytes.NewBufferString(`{"theme":"dark"}`)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, "/api/settings", body)
	req.AddCookie(&http.Cookie{Name: "status_session", Value: cookie})
	// No CSRF cookie/header.
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without CSRF, got %d body=%s", rec.Code, rec.Body.String())
	}

	body = bytes.NewBufferString(`{"theme":"dark"}`)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPatch, "/api/settings", body)
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with CSRF, got %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestCSRFCookieIssuedOnMe(t *testing.T) {
	h := newTestServer(t)
	_ = bootstrapAdmin(t, h)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	h.ServeHTTP(rec, req)
	if firstCookie(rec, "status_csrf") == "" {
		t.Fatal("expected status_csrf cookie on /api/me")
	}
}

func TestLoginExemptFromCSRF(t *testing.T) {
	h := newTestServer(t)
	_ = bootstrapAdmin(t, h)

	body := bytes.NewBufferString(`{"username":"admin","password":"password1234"}`)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/login", body)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login status = %d body=%s", rec.Code, rec.Body.String())
	}
	if firstCookie(rec, "status_csrf") == "" {
		t.Fatal("expected CSRF cookie after login")
	}
}
