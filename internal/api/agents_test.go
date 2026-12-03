package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/omidfarhang/status-omid-dev/internal/auth"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

func TestAgentEnrollmentCRUD(t *testing.T) {
	h, st := newTestServerWithStore(t)
	ctx := context.Background()

	body := bytes.NewBufferString(`{"username":"admin","password":"password123"}`)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/setup", body)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup: %d %s", rec.Code, rec.Body.String())
	}
	cookie := firstCookie(rec, "status_session")

	// Create remote agent — token returned once.
	payload, _ := json.Marshal(map[string]any{
		"name":              "edge-1",
		"labels_json":       `{"region":"eu"}`,
		"probe_address":     "10.0.0.5",
		"control_direction": "agent_to_main",
	})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/agents", bytes.NewReader(payload))
	req.AddCookie(&http.Cookie{Name: "status_session", Value: cookie})
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create agent: %d %s", rec.Code, rec.Body.String())
	}
	var created map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	token, _ := created["token"].(string)
	if token == "" || len(token) != 64 {
		t.Fatalf("expected 32-byte hex token, got %q", token)
	}
	agentID := int64(created["id"].(float64))
	if created["online"] != false {
		t.Fatalf("new agent should be offline, got %#v", created["online"])
	}

	// Get agent — token must not be present.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/agents/"+strconv.FormatInt(agentID, 10), nil)
	req.AddCookie(&http.Cookie{Name: "status_session", Value: cookie})
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("get agent: %d %s", rec.Code, rec.Body.String())
	}
	var got map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if _, ok := got["token"]; ok {
		t.Fatal("token must not appear on GET")
	}

	a, err := st.GetAgentByTokenHash(ctx, auth.HashToken(token))
	if err != nil {
		t.Fatalf("GetAgentByTokenHash: %v", err)
	}
	if a.ID != agentID {
		t.Fatalf("token resolved to %d, want %d", a.ID, agentID)
	}

	// Enrolled token works for agent heartbeat → online + version.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/agent/heartbeat", bytes.NewBufferString(`{"version":"agent-0.3.0"}`))
	req.Header.Set("Authorization", "Bearer "+token)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("agent heartbeat: %d %s", rec.Code, rec.Body.String())
	}
	online, err := st.GetAgent(ctx, agentID)
	if err != nil {
		t.Fatal(err)
	}
	if !online.Online || online.Version == nil || *online.Version != "agent-0.3.0" {
		t.Fatalf("after enroll heartbeat: %#v", online)
	}

	// Patch metadata.
	patch, _ := json.Marshal(map[string]any{
		"name":              "edge-1b",
		"labels_json":       `{"region":"us"}`,
		"probe_address":     "10.0.0.6",
		"control_direction": "agent_to_main",
	})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPatch, "/api/agents/"+strconv.FormatInt(agentID, 10), bytes.NewReader(patch))
	req.AddCookie(&http.Cookie{Name: "status_session", Value: cookie})
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch agent: %d %s", rec.Code, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if got["name"] != "edge-1b" {
		t.Fatalf("name = %#v", got["name"])
	}

	// Rotate token — old hash invalid, new token returned.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/agents/"+strconv.FormatInt(agentID, 10)+"/rotate-token", nil)
	req.AddCookie(&http.Cookie{Name: "status_session", Value: cookie})
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("rotate: %d %s", rec.Code, rec.Body.String())
	}
	var rotated map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &rotated)
	newToken, _ := rotated["token"].(string)
	if newToken == "" || newToken == token {
		t.Fatalf("expected new token, got %q", newToken)
	}
	if _, err := st.GetAgentByTokenHash(ctx, auth.HashToken(token)); err != store.ErrNotFound {
		t.Fatalf("old token should be invalid, err=%v", err)
	}
	if _, err := st.GetAgentByTokenHash(ctx, auth.HashToken(newToken)); err != nil {
		t.Fatalf("new token lookup: %v", err)
	}

	// Cannot delete local agent.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/agents", nil)
	req.AddCookie(&http.Cookie{Name: "status_session", Value: cookie})
	h.ServeHTTP(rec, req)
	var agents []map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &agents)
	var localID int64
	for _, ag := range agents {
		if slug, _ := ag["slug"].(string); slug == "local" {
			localID = int64(ag["id"].(float64))
			break
		}
	}
	if localID == 0 {
		t.Fatal("local agent missing")
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodDelete, "/api/agents/"+strconv.FormatInt(localID, 10), nil)
	req.AddCookie(&http.Cookie{Name: "status_session", Value: cookie})
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("delete local: want 400, got %d %s", rec.Code, rec.Body.String())
	}

	// Delete remote agent.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodDelete, "/api/agents/"+strconv.FormatInt(agentID, 10), nil)
	req.AddCookie(&http.Cookie{Name: "status_session", Value: cookie})
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete remote: %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/agents/"+strconv.FormatInt(agentID, 10), nil)
	req.AddCookie(&http.Cookie{Name: "status_session", Value: cookie})
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("get deleted: want 404, got %d", rec.Code)
	}
}
