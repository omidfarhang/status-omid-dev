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
)

func bootstrapAdmin(t *testing.T, h http.Handler) string {
	t.Helper()
	body := bytes.NewBufferString(`{"username":"admin","password":"password1234"}`)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/setup", body)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup status = %d body=%s", rec.Code, rec.Body.String())
	}
	cookie := firstCookie(rec, "status_session")
	if cookie == "" {
		t.Fatal("expected session cookie")
	}
	return cookie
}

func TestChangePasswordAndSettings(t *testing.T) {
	h := newTestServer(t)
	cookie := bootstrapAdmin(t, h)

	for _, change := range []struct {
		zone string
		code int
		want string
	}{
		{"Asia/Tehran", http.StatusOK, "Asia/Tehran"},
		{"Invalid/Zone", http.StatusBadRequest, "Asia/Tehran"},
		{"", http.StatusOK, ""},
	} {
		request := httptest.NewRequest(http.MethodPatch, "/api/settings", strings.NewReader(`{"timezone":"`+change.zone+`"}`))
		addSession(request, cookie)
		response := httptest.NewRecorder()
		h.ServeHTTP(response, request)
		if response.Code != change.code {
			t.Fatalf("timezone %q: status %d", change.zone, response.Code)
		}
		request = httptest.NewRequest(http.MethodGet, "/api/me", nil)
		addSession(request, cookie)
		response = httptest.NewRecorder()
		h.ServeHTTP(response, request)
		var profile struct {
			User struct {
				Timezone string `json:"timezone"`
			} `json:"user"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &profile); err != nil || profile.User.Timezone != change.want {
			t.Fatalf("saved timezone %q, want %q: %v", profile.User.Timezone, change.want, err)
		}
	}

	// Patch settings.
	body := bytes.NewBufferString(`{"public_url":"https://status.example","retention_days":14,"theme":"dark"}`)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, "/api/settings", body)
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch settings status = %d body=%s", rec.Code, rec.Body.String())
	}
	var settings map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &settings)
	if settings["public_url"] != "https://status.example" {
		t.Fatalf("public_url = %q", settings["public_url"])
	}
	if settings["retention_days"] != "14" {
		t.Fatalf("retention_days = %q", settings["retention_days"])
	}
	if settings["theme"] != "dark" {
		t.Fatalf("theme = %q", settings["theme"])
	}
	if !strings.Contains(settings["agent_retention"], "24h") {
		t.Fatalf("agent_retention = %q", settings["agent_retention"])
	}

	// Wrong current password rejected.
	body = bytes.NewBufferString(`{"current_password":"wrong","new_password":"password45678"}`)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/me/password", body)
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for wrong password, got %d", rec.Code)
	}

	// Change password.
	body = bytes.NewBufferString(`{"current_password":"password1234","new_password":"password45678"}`)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/me/password", body)
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("change password status = %d body=%s", rec.Code, rec.Body.String())
	}
	newCookie := firstCookie(rec, "status_session")
	if newCookie == "" {
		t.Fatal("expected rotated session cookie after password change")
	}
	if newCookie == cookie {
		t.Fatal("session cookie should change after password change")
	}

	// Old session must be revoked.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/me", nil)
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("me with old cookie status = %d body=%s", rec.Code, rec.Body.String())
	}
	var meOld map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &meOld)
	if auth, _ := meOld["authenticated"].(bool); auth {
		t.Fatal("old session should not remain authenticated after password change")
	}

	// Rotated session still works.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/me", nil)
	addSession(req, newCookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("me with new cookie status = %d body=%s", rec.Code, rec.Body.String())
	}
	var meNew map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &meNew)
	if auth, _ := meNew["authenticated"].(bool); !auth {
		t.Fatal("expected rotated session to remain authenticated")
	}

	// Login with new password.
	body = bytes.NewBufferString(`{"username":"admin","password":"password45678"}`)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/login", body)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login with new password status = %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestUpdateMe(t *testing.T) {
	h, st := newTestServerWithStore(t)
	cookie := bootstrapAdmin(t, h)
	ctx := context.Background()

	// Happy path: local user updates display name + email.
	body := bytes.NewBufferString(`{"display_name":"Admin User","email":"admin@example.com"}`)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, "/api/me", body)
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("update me status = %d body=%s", rec.Code, rec.Body.String())
	}
	var me map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &me)
	if me["display_name"] != "Admin User" {
		t.Fatalf("display_name = %#v", me["display_name"])
	}
	if me["email"] != "admin@example.com" {
		t.Fatalf("email = %#v", me["email"])
	}

	// Create another local user with a unique email.
	body = bytes.NewBufferString(`{"username":"other","password":"password1234","role":"viewer","email":"other@example.com"}`)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/users", body)
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create other: %d %s", rec.Code, rec.Body.String())
	}

	// Duplicate email rejected.
	body = bytes.NewBufferString(`{"email":"Other@example.com"}`)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPatch, "/api/me", body)
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for duplicate email, got %d body=%s", rec.Code, rec.Body.String())
	}

	// Invalid email rejected.
	body = bytes.NewBufferString(`{"email":"not-an-email"}`)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPatch, "/api/me", body)
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid email, got %d body=%s", rec.Code, rec.Body.String())
	}

	// SSO users cannot change email.
	_, err := st.DB.ExecContext(ctx, `
		UPDATE users SET auth_provider = 'oidc', external_subject = 'sso-sub-1' WHERE username = 'admin'
	`)
	if err != nil {
		t.Fatalf("mark admin as SSO: %v", err)
	}
	body = bytes.NewBufferString(`{"email":"new@example.com"}`)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPatch, "/api/me", body)
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for SSO email change, got %d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "identity provider") {
		t.Fatalf("expected IdP message, got %s", rec.Body.String())
	}

	// SSO users can still update display name.
	body = bytes.NewBufferString(`{"display_name":"SSO Admin"}`)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPatch, "/api/me", body)
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("SSO display name update status = %d body=%s", rec.Code, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &me)
	if me["display_name"] != "SSO Admin" {
		t.Fatalf("display_name after SSO update = %#v", me["display_name"])
	}
}

func TestRetentionPrune(t *testing.T) {
	h, st := newTestServerWithStore(t)
	cookie := bootstrapAdmin(t, h)

	ctx := context.Background()
	var agentID int64
	if err := st.DB.QueryRowContext(ctx, `SELECT id FROM agents WHERE slug = 'local'`).Scan(&agentID); err != nil {
		t.Fatalf("local agent: %v", err)
	}
	payload, _ := json.Marshal(map[string]any{
		"name":           "Prune Probe",
		"type":           "tcp",
		"config":         map[string]any{"host": "127.0.0.1", "port": 9},
		"interval_sec":   60,
		"timeout_ms":     500,
		"fail_threshold": 2,
		"agent_ids":      []int64{agentID},
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/checks", bytes.NewReader(payload))
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create check: %d %s", rec.Code, rec.Body.String())
	}
	var created map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	checkID := int64(created["id"].(float64))

	old := time.Now().UTC().Add(-48 * time.Hour)
	fresh := time.Now().UTC()
	_, err := st.DB.ExecContext(ctx, `
		INSERT INTO results (id, check_id, agent_id, ok, latency_ms, message, checked_at)
		VALUES ('old-1', ?, ?, 1, 10, 'old', ?), ('new-1', ?, ?, 1, 10, 'new', ?)
	`, checkID, agentID, old.Format(time.RFC3339Nano), checkID, agentID, fresh.Format(time.RFC3339Nano))
	if err != nil {
		t.Fatalf("insert results: %v", err)
	}

	n, err := st.PruneResults(ctx, time.Now().UTC().Add(-24*time.Hour))
	if err != nil {
		t.Fatalf("prune: %v", err)
	}
	if n != 1 {
		t.Fatalf("pruned = %d, want 1", n)
	}

	var remaining int
	_ = st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM results`).Scan(&remaining)
	if remaining != 1 {
		t.Fatalf("remaining = %d", remaining)
	}

	oldIncident, err := st.DB.ExecInsertID(ctx, `
		INSERT INTO incidents (check_id, status, opened_at, resolved_at, summary)
		VALUES (?, 'resolved', ?, ?, 'old outage')
	`, checkID, old.Format(time.RFC3339Nano), old.Format(time.RFC3339Nano))
	if err != nil {
		t.Fatalf("insert old incident: %v", err)
	}
	_, err = st.DB.ExecContext(ctx, `
		INSERT INTO incident_updates (incident_id, status, message)
		VALUES (?, 'resolved', 'done')
	`, oldIncident)
	if err != nil {
		t.Fatalf("insert incident update: %v", err)
	}
	freshOpened := fresh.Add(-time.Hour)
	_, err = st.DB.ExecContext(ctx, `
		INSERT INTO incidents (check_id, status, opened_at, resolved_at, summary)
		VALUES (?, 'resolved', ?, ?, 'recent outage'),
		       (?, 'open', ?, NULL, 'still open')
	`, checkID, freshOpened.Format(time.RFC3339Nano), fresh.Format(time.RFC3339Nano),
		checkID, freshOpened.Format(time.RFC3339Nano))
	if err != nil {
		t.Fatalf("insert recent/open incidents: %v", err)
	}

	_, err = st.DB.ExecContext(ctx, `
		INSERT INTO alert_events (dedupe_key, status, detail, created_at)
		VALUES ('old-alert', 'sent', 'old', ?),
		       ('new-alert', 'sent', 'new', ?)
	`, old.Format(time.RFC3339Nano), fresh.Format(time.RFC3339Nano))
	if err != nil {
		t.Fatalf("insert alert_events: %v", err)
	}

	cutoff := time.Now().UTC().Add(-24 * time.Hour)
	ae, err := st.PruneAlertEvents(ctx, cutoff)
	if err != nil {
		t.Fatalf("prune alert_events: %v", err)
	}
	if ae != 1 {
		t.Fatalf("pruned alert_events = %d, want 1", ae)
	}
	inc, err := st.PruneResolvedIncidents(ctx, cutoff)
	if err != nil {
		t.Fatalf("prune incidents: %v", err)
	}
	if inc != 1 {
		t.Fatalf("pruned incidents = %d, want 1", inc)
	}

	var incidentsLeft, updatesLeft, alertsLeft int
	_ = st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM incidents`).Scan(&incidentsLeft)
	_ = st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM incident_updates`).Scan(&updatesLeft)
	_ = st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM alert_events`).Scan(&alertsLeft)
	if incidentsLeft != 2 || updatesLeft != 0 || alertsLeft != 1 {
		t.Fatalf("after prune incidents=%d updates=%d alerts=%d", incidentsLeft, updatesLeft, alertsLeft)
	}

	if days := st.RetentionDays(ctx, 30); days != 30 {
		// default from migration seed is 30
		t.Fatalf("RetentionDays = %d", days)
	}
	_, err = st.DB.ExecContext(ctx, `
		INSERT INTO settings (key, value) VALUES ('retention_days', '7')
		ON CONFLICT(key) DO UPDATE SET value = excluded.value
	`)
	if err != nil {
		t.Fatalf("set retention: %v", err)
	}
	if days := st.RetentionDays(ctx, 30); days != 7 {
		t.Fatalf("RetentionDays after update = %d", days)
	}
}

func TestLoginRateLimit(t *testing.T) {
	// Login limiter is 20/min — send 25 failing logins and expect at least one 429.
	h := newTestServer(t)
	_ = bootstrapAdmin(t, h)

	saw429 := false
	for i := 0; i < 25; i++ {
		body := bytes.NewBufferString(`{"username":"admin","password":"nope"}`)
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/login", body)
		req.RemoteAddr = "203.0.113.10:12345"
		h.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			saw429 = true
			break
		}
	}
	if !saw429 {
		t.Fatal("expected rate limit on login")
	}
}

func TestPublicStatusRateLimit(t *testing.T) {
	// Public status limiter is 120/min — shared across /status and /status/{slug}.
	h := newTestServer(t)
	const ip = "203.0.113.77:12345"
	saw429 := false
	for i := 0; i < 125; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/public/status", nil)
		req.RemoteAddr = ip
		h.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			saw429 = true
			break
		}
		if rec.Code != http.StatusOK {
			t.Fatalf("req %d: unexpected status %d body=%s", i+1, rec.Code, rec.Body.String())
		}
	}
	if !saw429 {
		t.Fatal("expected rate limit on public status")
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/public/status/any-slug", nil)
	req.RemoteAddr = ip
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on slug route after limit, got %d", rec.Code)
	}
}
