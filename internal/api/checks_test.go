package api_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func TestCheckCRUDAndOverview(t *testing.T) {
	h := newTestServer(t)

	// Setup admin + local agent.
	body := bytes.NewBufferString(`{"username":"admin","password":"password1234"}`)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/setup", body)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup: %d %s", rec.Code, rec.Body.String())
	}
	cookie := firstCookie(rec, "status_session")

	// List agents — local present.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/agents", nil)
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("agents: %d", rec.Code)
	}
	agents := decodePage[map[string]any](t, rec.Body.Bytes()).Items
	if len(agents) < 1 {
		t.Fatal("expected local agent")
	}
	agentID := int64(agents[0]["id"].(float64))

	// Create HTTP check assigned to local.
	checkInput := map[string]any{
		"name":           "Local HTTP",
		"type":           "http",
		"config":         map[string]any{"url": "http://127.0.0.1:9", "expected_status": 200},
		"interval_sec":   60,
		"timeout_ms":     500,
		"fail_threshold": 2,
		"agent_ids":      []int64{agentID},
	}
	payload, _ := json.Marshal(checkInput)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/checks", bytes.NewReader(payload))
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create check: %d %s", rec.Code, rec.Body.String())
	}
	var created map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	checkID := int64(created["id"].(float64))
	if created["incident_logging_enabled"] != true {
		t.Fatal("incident logging should default to enabled")
	}

	checkInput["incident_logging_enabled"] = false
	for _, explicit := range []bool{true, false} {
		if !explicit {
			delete(checkInput, "incident_logging_enabled")
		}
		payload, _ := json.Marshal(checkInput)
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPut, "/api/checks/"+strconv.FormatInt(checkID, 10), bytes.NewReader(payload))
		addSession(req, cookie)
		h.ServeHTTP(rec, req)
		var updated map[string]any
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &updated) != nil || updated["incident_logging_enabled"] != false {
			t.Fatalf("expected logging disabled (explicit=%v): %d %s", explicit, rec.Code, rec.Body.String())
		}
	}

	// Detail with history window
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/checks/"+strconv.FormatInt(checkID, 10)+"?window=24h", nil)
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("get check: %d %s", rec.Code, rec.Body.String())
	}
	var detail map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &detail)
	stats, _ := detail["stats"].(map[string]any)
	if stats == nil {
		t.Fatalf("expected stats on check detail")
	}
	if stats["history_window"] != "24h" {
		t.Fatalf("expected history_window=24h, got %#v", stats["history_window"])
	}
	if _, ok := stats["history"]; !ok {
		t.Fatalf("expected history buckets on check stats")
	}

	// List filters: type=http + agent_id + status strip window
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(
		http.MethodGet,
		"/api/checks?type=http&agent_id="+strconv.FormatInt(agentID, 10)+"&state=unknown&window=60m",
		nil,
	)
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list filtered: %d %s", rec.Code, rec.Body.String())
	}
	filtered := decodePage[map[string]any](t, rec.Body.Bytes()).Items
	if len(filtered) != 1 {
		t.Fatalf("expected 1 filtered check, got %d", len(filtered))
	}
	strip, _ := filtered[0]["status_strip"].([]any)
	if len(strip) != 60 {
		t.Fatalf("expected 60 status_strip cells for 60m, got %d", len(strip))
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/checks?type=tcp", nil)
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	filtered = decodePage[map[string]any](t, rec.Body.Bytes()).Items
	if len(filtered) != 0 {
		t.Fatalf("expected no tcp checks, got %d", len(filtered))
	}

	// Overview has unknown check.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/overview", nil)
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("overview: %d", rec.Code)
	}
	var ov map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &ov)
	if ov["checks_unknown"].(float64) < 1 && ov["checks_up"].(float64) < 1 && ov["checks_down"].(float64) < 1 {
		t.Fatalf("expected check counted in overview: %#v", ov)
	}

	// Delete
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodDelete, "/api/checks/"+strconv.FormatInt(checkID, 10), nil)
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete: %d", rec.Code)
	}
}
