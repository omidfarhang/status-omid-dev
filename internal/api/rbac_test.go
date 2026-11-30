package api_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/omidfarhang/status-omid-dev/internal/models"
)

func TestRBACViewerCannotMutate(t *testing.T) {
	h := newTestServer(t)
	adminCookie := bootstrapAdmin(t, h)

	// Create viewer via admin API.
	body := bytes.NewBufferString(`{"username":"viewer1","password":"password123","role":"viewer"}`)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/users", body)
	req.AddCookie(&http.Cookie{Name: "status_session", Value: adminCookie})
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create user status=%d body=%s", rec.Code, rec.Body.String())
	}

	// Login as viewer.
	body = bytes.NewBufferString(`{"username":"viewer1","password":"password123"}`)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/login", body)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("viewer login status=%d body=%s", rec.Code, rec.Body.String())
	}
	viewerCookie := firstCookie(rec, "status_session")

	// Viewer can read overview.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/overview", nil)
	req.AddCookie(&http.Cookie{Name: "status_session", Value: viewerCookie})
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("viewer overview status=%d", rec.Code)
	}

	// Viewer cannot create checks.
	body = bytes.NewBufferString(`{"name":"x","type":"http","config":{"url":"https://example.com"},"agent_ids":[1]}`)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/checks", body)
	req.AddCookie(&http.Cookie{Name: "status_session", Value: viewerCookie})
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for viewer create check, got %d", rec.Code)
	}

	// Viewer cannot list users.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/users", nil)
	req.AddCookie(&http.Cookie{Name: "status_session", Value: viewerCookie})
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for viewer list users, got %d", rec.Code)
	}
}

func TestTeamsACL(t *testing.T) {
	h := newTestServer(t)
	adminCookie := bootstrapAdmin(t, h)

	// Create team + viewer member.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/users", bytes.NewBufferString(
		`{"username":"alice","password":"password123","role":"viewer"}`,
	))
	req.AddCookie(&http.Cookie{Name: "status_session", Value: adminCookie})
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create alice: %d %s", rec.Code, rec.Body.String())
	}
	var alice models.User
	_ = json.Unmarshal(rec.Body.Bytes(), &alice)

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/teams", bytes.NewBufferString(
		`{"name":"Edge","description":"edge sites","member_ids":[`+itoa(alice.ID)+`]}`,
	))
	req.AddCookie(&http.Cookie{Name: "status_session", Value: adminCookie})
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create team: %d %s", rec.Code, rec.Body.String())
	}
	var team models.Team
	_ = json.Unmarshal(rec.Body.Bytes(), &team)

	// Create check owned by team and an unowned check.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/checks", bytes.NewBufferString(
		`{"name":"team-check","type":"http","config":{"url":"https://a.example"},"agent_ids":[1],"team_id":`+itoa(team.ID)+`}`,
	))
	req.AddCookie(&http.Cookie{Name: "status_session", Value: adminCookie})
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create team check: %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/checks", bytes.NewBufferString(
		`{"name":"shared-check","type":"http","config":{"url":"https://b.example"},"agent_ids":[1]}`,
	))
	req.AddCookie(&http.Cookie{Name: "status_session", Value: adminCookie})
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create shared check: %d %s", rec.Code, rec.Body.String())
	}

	// Create another team + check Alice cannot see.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/teams", bytes.NewBufferString(`{"name":"Other","member_ids":[]}`))
	req.AddCookie(&http.Cookie{Name: "status_session", Value: adminCookie})
	h.ServeHTTP(rec, req)
	var other models.Team
	_ = json.Unmarshal(rec.Body.Bytes(), &other)

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/checks", bytes.NewBufferString(
		`{"name":"secret-check","type":"http","config":{"url":"https://c.example"},"agent_ids":[1],"team_id":`+itoa(other.ID)+`}`,
	))
	req.AddCookie(&http.Cookie{Name: "status_session", Value: adminCookie})
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create secret check: %d %s", rec.Code, rec.Body.String())
	}

	// Login as Alice.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/login", bytes.NewBufferString(
		`{"username":"alice","password":"password123"}`,
	))
	h.ServeHTTP(rec, req)
	aliceCookie := firstCookie(rec, "status_session")

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/checks", nil)
	req.AddCookie(&http.Cookie{Name: "status_session", Value: aliceCookie})
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("alice list checks: %d", rec.Code)
	}
	var checks []models.Check
	_ = json.Unmarshal(rec.Body.Bytes(), &checks)
	names := map[string]bool{}
	for _, c := range checks {
		names[c.Name] = true
	}
	if !names["team-check"] || !names["shared-check"] {
		t.Fatalf("alice should see team + shared checks, got %#v", names)
	}
	if names["secret-check"] {
		t.Fatalf("alice should not see other team's check")
	}
}

func TestSSOConfigAndLocalLoginDisable(t *testing.T) {
	h := newTestServer(t)
	adminCookie := bootstrapAdmin(t, h)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/auth/sso", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("sso status: %d", rec.Code)
	}
	var st models.SSOPublicStatus
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	if !st.LocalLoginEnabled {
		t.Fatal("expected local login enabled by default")
	}

	// Disable local login without enabling SSO should fail.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/api/settings/sso", bytes.NewBufferString(
		`{"local_login_enabled":false,"default_role":"viewer","oidc":{"enabled":false},"saml":{"enabled":false}}`,
	))
	req.AddCookie(&http.Cookie{Name: "status_session", Value: adminCookie})
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected bad request when disabling all login methods, got %d %s", rec.Code, rec.Body.String())
	}
}

