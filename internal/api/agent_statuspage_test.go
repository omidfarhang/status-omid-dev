package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

func TestAgentStatusPageAPI(t *testing.T) {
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

	payload, _ := json.Marshal(map[string]any{
		"name":              "edge-sp",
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
	agentID := int64(created["id"].(float64))

	localID, err := st.LocalAgentID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	check, err := st.CreateCheck(ctx, store.CreateCheckInput{
		Name: "c1", Type: models.CheckTypeTCP,
		Config:      json.RawMessage(`{"host":"127.0.0.1","port":9}`),
		IntervalSec: 30, TimeoutMs: 1000, FailThreshold: 2,
		AgentIDs: []int64{agentID, localID},
	})
	if err != nil {
		t.Fatal(err)
	}

	path := "/api/agents/" + strconv.FormatInt(agentID, 10) + "/status-page"

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, path, nil)
	req.AddCookie(&http.Cookie{Name: "status_session", Value: cookie})
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("get: %d %s", rec.Code, rec.Body.String())
	}
	var cfg models.AgentStatusPageConfig
	_ = json.Unmarshal(rec.Body.Bytes(), &cfg)
	if cfg.Enabled {
		t.Fatal("default enabled")
	}

	put, _ := json.Marshal(map[string]any{
		"enabled":     true,
		"listen_addr": "0.0.0.0:8090",
		"title":       "Edge",
		"blurb":       "hi",
		"check_ids":   []int64{check.ID},
	})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, path, bytes.NewReader(put))
	req.AddCookie(&http.Cookie{Name: "status_session", Value: cookie})
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("put: %d %s", rec.Code, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &cfg)
	if !cfg.Enabled || cfg.Title != "Edge" || len(cfg.CheckIDs) != 1 {
		t.Fatalf("cfg=%#v", cfg)
	}

	snap, err := st.AgentConfigSnapshot(ctx, agentID)
	if err != nil {
		t.Fatal(err)
	}
	if !snap.StatusPage.Enabled || snap.StatusPage.Title != "Edge" {
		t.Fatalf("snap=%#v", snap.StatusPage)
	}
}
