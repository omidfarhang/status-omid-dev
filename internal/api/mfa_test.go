package api_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
)

func TestLoginRequiresTOTPWhenEnabled(t *testing.T) {
	h := newTestServer(t)

	body := bytes.NewBufferString(`{"username":"admin","password":"password123"}`)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/setup", body)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup status=%d body=%s", rec.Code, rec.Body.String())
	}
	cookie := firstCookie(rec, "status_session")
	if cookie == "" {
		t.Fatal("expected session cookie after setup")
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/me/2fa/totp/begin", nil)
	req.AddCookie(&http.Cookie{Name: "status_session", Value: cookie})
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("totp begin status=%d body=%s", rec.Code, rec.Body.String())
	}
	var begin map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &begin); err != nil {
		t.Fatal(err)
	}
	code, err := totp.GenerateCode(begin["secret"], time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/me/2fa/totp/confirm", bytes.NewBufferString(`{"code":"`+code+`"}`))
	req.AddCookie(&http.Cookie{Name: "status_session", Value: cookie})
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("totp confirm status=%d body=%s", rec.Code, rec.Body.String())
	}
	var confirm struct {
		RecoveryCodes []string `json:"recovery_codes"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &confirm)
	if len(confirm.RecoveryCodes) == 0 {
		t.Fatal("expected recovery codes")
	}

	// Logout then password login should demand MFA.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/logout", nil)
	req.AddCookie(&http.Cookie{Name: "status_session", Value: cookie})
	h.ServeHTTP(rec, req)

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/login", bytes.NewBufferString(
		`{"username":"admin","password":"password123"}`,
	))
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login status=%d body=%s", rec.Code, rec.Body.String())
	}
	var login map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &login)
	if login["mfa_required"] != true {
		t.Fatalf("expected mfa_required, got %#v", login)
	}
	if login["authenticated"] != false {
		t.Fatalf("expected not authenticated yet, got %#v", login)
	}
	mfaToken, _ := login["mfa_token"].(string)
	if mfaToken == "" {
		t.Fatal("expected mfa_token")
	}
	if firstCookie(rec, "status_session") != "" {
		t.Fatal("should not set session cookie before MFA")
	}

	live, err := totp.GenerateCode(begin["secret"], time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/login/mfa/totp", bytes.NewBufferString(
		`{"mfa_token":"`+mfaToken+`","code":"`+live+`"}`,
	))
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("mfa verify status=%d body=%s", rec.Code, rec.Body.String())
	}
	if firstCookie(rec, "status_session") == "" {
		t.Fatal("expected session cookie after MFA")
	}
	var done map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &done)
	if done["authenticated"] != true {
		t.Fatalf("expected authenticated, got %#v", done)
	}
}
