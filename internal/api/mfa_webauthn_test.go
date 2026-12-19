package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWebAuthnRegisterBeginRequiresDiscoverableCredential(t *testing.T) {
	h := newTestServer(t)
	cookie := bootstrapAdmin(t, h)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/me/2fa/webauthn/register/begin", nil)
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("register begin status = %d body=%s", rec.Code, rec.Body.String())
	}

	var begin struct {
		PublicKey json.RawMessage `json:"publicKey"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &begin); err != nil {
		t.Fatalf("decode begin response: %v", err)
	}
	var options struct {
		AuthenticatorSelection struct {
			ResidentKey        string `json:"residentKey"`
			RequireResidentKey bool   `json:"requireResidentKey"`
		} `json:"authenticatorSelection"`
	}
	if err := json.Unmarshal(begin.PublicKey, &options); err != nil {
		t.Fatalf("decode creation options: %v", err)
	}
	if options.AuthenticatorSelection.ResidentKey != "required" {
		t.Fatalf("residentKey = %q, want required", options.AuthenticatorSelection.ResidentKey)
	}
	if !options.AuthenticatorSelection.RequireResidentKey {
		t.Fatal("requireResidentKey = false, want true")
	}
}
