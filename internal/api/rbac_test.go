package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

func TestRBACViewerCannotMutate(t *testing.T) {
	h := newTestServer(t)
	adminCookie := bootstrapAdmin(t, h)

	// Create viewer via admin API.
	body := bytes.NewBufferString(`{"username":"viewer1","password":"password1234","role":"viewer"}`)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/users", body)
	addSession(req, adminCookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create user status=%d body=%s", rec.Code, rec.Body.String())
	}

	// Login as viewer.
	body = bytes.NewBufferString(`{"username":"viewer1","password":"password1234"}`)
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
	addSession(req, viewerCookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("viewer overview status=%d", rec.Code)
	}

	// Viewer cannot create checks.
	body = bytes.NewBufferString(`{"name":"x","type":"http","config":{"url":"https://example.com"},"agent_ids":[1]}`)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/checks", body)
	addSession(req, viewerCookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for viewer create check, got %d", rec.Code)
	}

	// Viewer cannot list users.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/users", nil)
	addSession(req, viewerCookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for viewer list users, got %d", rec.Code)
	}
}

func TestTeamsACL(t *testing.T) {
	h, st := newTestServerWithStore(t)
	adminCookie := bootstrapAdmin(t, h)
	ctx := context.Background()

	// Create team + viewer member.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/users", bytes.NewBufferString(
		`{"username":"alice","password":"password1234","role":"viewer"}`,
	))
	addSession(req, adminCookie)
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
	addSession(req, adminCookie)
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
	addSession(req, adminCookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create team check: %d %s", rec.Code, rec.Body.String())
	}
	var teamCheck models.Check
	_ = json.Unmarshal(rec.Body.Bytes(), &teamCheck)

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/checks", bytes.NewBufferString(
		`{"name":"shared-check","type":"http","config":{"url":"https://b.example"},"agent_ids":[1]}`,
	))
	addSession(req, adminCookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create shared check: %d %s", rec.Code, rec.Body.String())
	}
	var sharedCheck models.Check
	_ = json.Unmarshal(rec.Body.Bytes(), &sharedCheck)

	// Create another team + check Alice cannot see.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/teams", bytes.NewBufferString(`{"name":"Other","member_ids":[]}`))
	addSession(req, adminCookie)
	h.ServeHTTP(rec, req)
	var other models.Team
	_ = json.Unmarshal(rec.Body.Bytes(), &other)

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/checks", bytes.NewBufferString(
		`{"name":"secret-check","type":"http","config":{"url":"https://secret.example/internal"},"agent_ids":[1],"team_id":`+itoa(other.ID)+`}`,
	))
	addSession(req, adminCookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create secret check: %d %s", rec.Code, rec.Body.String())
	}
	var secretCheck models.Check
	_ = json.Unmarshal(rec.Body.Bytes(), &secretCheck)

	// Other-team agent for status-page IDOR coverage.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/agents", bytes.NewBufferString(
		`{"name":"secret-agent","control_direction":"agent_to_main","team_id":`+itoa(other.ID)+`}`,
	))
	addSession(req, adminCookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create secret agent: %d %s", rec.Code, rec.Body.String())
	}
	var secretAgent models.Agent
	_ = json.Unmarshal(rec.Body.Bytes(), &secretAgent)

	now := time.Now().UTC()
	if err := st.SetCheckState(ctx, secretCheck.ID, models.StateDown); err != nil {
		t.Fatal(err)
	}
	if err := st.SetCheckState(ctx, teamCheck.ID, models.StateWarn); err != nil {
		t.Fatal(err)
	}
	secretInc, err := st.OpenIncident(ctx, secretCheck.ID, "secret down", now)
	if err != nil {
		t.Fatal(err)
	}
	teamInc, err := st.OpenIncident(ctx, teamCheck.ID, "team warn", now.Add(-time.Second))
	if err != nil {
		t.Fatal(err)
	}
	for index := range 5 {
		opened := now.Add(time.Duration(index+1) * time.Minute)
		if _, err := st.OpenIncident(ctx, sharedCheck.ID, "shared down", opened); err != nil {
			t.Fatal(err)
		}
		if _, err := st.ResolveOpenIncident(ctx, sharedCheck.ID, opened.Add(time.Second)); err != nil {
			t.Fatal(err)
		}
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/overview", nil)
	addSession(req, adminCookie)
	h.ServeHTTP(rec, req)
	var adminOverview models.Overview
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &adminOverview) != nil {
		t.Fatalf("admin overview: %d %s", rec.Code, rec.Body.String())
	}
	if incidents := adminOverview.RecentIncidents; len(incidents) != 5 || incidents[0].ID != secretInc.ID || incidents[1].ID != teamInc.ID {
		t.Fatalf("admin overview should prioritize open incidents: %#v", incidents)
	}

	secretWin, err := st.CreateMaintenanceWindow(ctx, store.CreateMaintenanceWindowInput{
		Title: "secret only", StartsAt: now.Add(-time.Hour), EndsAt: now.Add(time.Hour),
		Timezone: "UTC", Enabled: true, CheckIDs: []int64{secretCheck.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	mixedWin, err := st.CreateMaintenanceWindow(ctx, store.CreateMaintenanceWindowInput{
		Title: "mixed", StartsAt: now.Add(-time.Hour), EndsAt: now.Add(time.Hour),
		Timezone: "UTC", Enabled: true, CheckIDs: []int64{secretCheck.ID, teamCheck.ID, sharedCheck.ID},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Login as Alice (re-login so TeamIDs are on the session user).
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/login", bytes.NewBufferString(
		`{"username":"alice","password":"password1234"}`,
	))
	h.ServeHTTP(rec, req)
	aliceCookie := firstCookie(rec, "status_session")

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/monitoring", nil)
	addSession(req, aliceCookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || decodePage[store.MonitoringRow](t, rec.Body.Bytes()).Total != 2 {
		t.Fatalf("viewer monitoring: %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/monitoring?history=1&agent_id=1&check_id="+itoa(secretCheck.ID), nil)
	addSession(req, aliceCookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("private history: %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/checks", nil)
	addSession(req, aliceCookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("alice list checks: %d", rec.Code)
	}
	checks := decodePage[models.Check](t, rec.Body.Bytes()).Items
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

	// Overview: no secret TopProblems / config_json leak; counts scoped.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/overview", nil)
	addSession(req, aliceCookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("alice overview: %d %s", rec.Code, rec.Body.String())
	}
	var ov models.Overview
	_ = json.Unmarshal(rec.Body.Bytes(), &ov)
	if ov.ChecksDown != 0 {
		t.Fatalf("alice checks_down=%d want 0 (secret down hidden)", ov.ChecksDown)
	}
	if ov.ChecksWarn != 1 {
		t.Fatalf("alice checks_warn=%d want 1", ov.ChecksWarn)
	}
	for _, p := range ov.TopProblems {
		if p.Name == "secret-check" || p.ID == secretCheck.ID {
			t.Fatalf("alice TopProblems leaked secret check: %#v", p)
		}
		if strings.Contains(p.ConfigJSON, "secret.example") {
			t.Fatalf("alice TopProblems leaked secret config_json: %s", p.ConfigJSON)
		}
	}
	if len(ov.RecentIncidents) != 5 || ov.RecentIncidents[0].ID != teamInc.ID {
		t.Fatalf("alice overview should prioritize visible open incidents: %#v", ov.RecentIncidents)
	}
	for _, inc := range ov.RecentIncidents {
		if inc.ID == secretInc.ID || inc.CheckID == secretCheck.ID {
			t.Fatalf("alice RecentIncidents leaked secret: %#v", inc)
		}
	}

	if len(ov.OfflineAgents) != 0 {
		t.Fatalf("viewer saw hidden offline agents: %+v", ov.OfflineAgents)
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/agents?status=offline", nil)
	addSession(req, adminCookie)
	h.ServeHTTP(rec, req)
	if agents := decodePage[models.Agent](t, rec.Body.Bytes()); agents.Total != 1 || agents.Items[0].ID != secretAgent.ID {
		t.Fatalf("unexpected offline agents: %+v", agents)
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/incidents?interval=minute&opened_at="+now.Truncate(time.Minute).Add(2*time.Minute).Format(time.RFC3339), nil)
	addSession(req, aliceCookie)
	h.ServeHTTP(rec, req)
	if page := decodePage[models.Incident](t, rec.Body.Bytes()); page.Total != 1 || page.Items[0].CheckID != sharedCheck.ID {
		t.Fatalf("unexpected incident interval: %+v", page)
	}

	// Incidents list/get scoped.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/incidents", nil)
	addSession(req, aliceCookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("alice incidents: %d", rec.Code)
	}
	incs := decodePage[models.Incident](t, rec.Body.Bytes()).Items
	seenTeam, seenSecret := false, false
	for _, inc := range incs {
		if inc.ID == teamInc.ID {
			seenTeam = true
		}
		if inc.ID == secretInc.ID || inc.CheckName == "secret-check" {
			seenSecret = true
		}
	}
	if !seenTeam {
		t.Fatalf("alice should see team incident, got %#v", incs)
	}
	if seenSecret {
		t.Fatalf("alice should not see secret incident, got %#v", incs)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/incidents/"+itoa(secretInc.ID), nil)
	addSession(req, aliceCookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("alice get secret incident want 404, got %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/incidents/"+itoa(teamInc.ID), nil)
	addSession(req, aliceCookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("alice get team incident: %d %s", rec.Code, rec.Body.String())
	}

	// Agent status-page GET must not IDOR across teams.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/agents/"+itoa(secretAgent.ID)+"/status-page", nil)
	addSession(req, aliceCookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("alice secret agent status-page want 404, got %d %s", rec.Code, rec.Body.String())
	}

	// Maintenance: hide secret-only; strip forbidden ids from mixed.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/maintenance-windows", nil)
	addSession(req, aliceCookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("alice maintenance list: %d", rec.Code)
	}
	wins := decodePage[models.MaintenanceWindow](t, rec.Body.Bytes()).Items
	byID := map[int64]models.MaintenanceWindow{}
	for _, w := range wins {
		byID[w.ID] = w
	}
	if _, ok := byID[secretWin.ID]; ok {
		t.Fatalf("alice should not see secret-only maintenance window")
	}
	mixed, ok := byID[mixedWin.ID]
	if !ok {
		t.Fatalf("alice should see mixed maintenance window")
	}
	for _, id := range mixed.CheckIDs {
		if id == secretCheck.ID {
			t.Fatalf("mixed window still exposes secret check_id: %#v", mixed.CheckIDs)
		}
	}
	if len(mixed.CheckIDs) != 2 {
		t.Fatalf("mixed check_ids=%#v want team+shared only", mixed.CheckIDs)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/maintenance-windows/"+itoa(secretWin.ID), nil)
	addSession(req, aliceCookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("alice get secret window want 404, got %d", rec.Code)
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
	addSession(req, adminCookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected bad request when disabling all login methods, got %d %s", rec.Code, rec.Body.String())
	}
}
