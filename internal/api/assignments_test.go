package api_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func TestAssignmentEndpoints(t *testing.T) {
	h := newTestServer(t)

	body := bytes.NewBufferString(`{"username":"admin","password":"password1234"}`)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/setup", body)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup: %d %s", rec.Code, rec.Body.String())
	}
	cookie := firstCookie(rec, "status_session")

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/agents", nil)
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	agents := decodePage[map[string]any](t, rec.Body.Bytes()).Items
	if len(agents) == 0 {
		t.Fatal("expected agents")
	}
	localID := int64(agents[0]["id"].(float64))

	payload, _ := json.Marshal(map[string]any{
		"name":             "r1",
		"labels_json":      "{}",
		"control_direction": "agent_to_main",
	})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/agents", bytes.NewReader(payload))
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create agent: %d %s", rec.Code, rec.Body.String())
	}
	var remote map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &remote)
	remoteID := int64(remote["id"].(float64))

	checkPayload, _ := json.Marshal(map[string]any{
		"name":           "Assign me",
		"type":           "http",
		"config":         map[string]any{"url": "https://example.com", "expected_status": 200},
		"interval_sec":   60,
		"timeout_ms":     500,
		"fail_threshold": 2,
		"agent_ids":      []int64{localID},
	})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/checks", bytes.NewReader(checkPayload))
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create check: %d %s", rec.Code, rec.Body.String())
	}
	var check map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &check)
	checkID := int64(check["id"].(float64))

	// PUT check assignments
	assignBody, _ := json.Marshal(map[string]any{"agent_ids": []int64{localID, remoteID}})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/api/checks/"+strconv.FormatInt(checkID, 10)+"/assignments", bytes.NewReader(assignBody))
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("put check assignments: %d %s", rec.Code, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &check)
	ids, _ := check["agent_ids"].([]any)
	if len(ids) != 2 {
		t.Fatalf("expected 2 agent_ids, got %#v", check["agent_ids"])
	}

	// PUT agent assignments (detach local from this check)
	agentAssign, _ := json.Marshal(map[string]any{"check_ids": []int64{}})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/api/agents/"+strconv.FormatInt(localID, 10)+"/assignments", bytes.NewReader(agentAssign))
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("put agent assignments: %d %s", rec.Code, rec.Body.String())
	}

	// Bulk assign local back
	bulk, _ := json.Marshal(map[string]any{
		"check_ids": []int64{checkID},
		"agent_ids": []int64{localID},
		"op":        "assign",
	})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/assignments", bytes.NewReader(bulk))
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("bulk assign: %d %s", rec.Code, rec.Body.String())
	}

	// Bulk detach that would leave zero agents should fail
	badBulk, _ := json.Marshal(map[string]any{
		"check_ids": []int64{checkID},
		"agent_ids": []int64{localID, remoteID},
		"op":        "detach",
	})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/assignments", bytes.NewReader(badBulk))
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected bad request for empty detach, got %d %s", rec.Code, rec.Body.String())
	}
}
