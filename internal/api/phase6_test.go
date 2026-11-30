package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/scheduler"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

func TestStatusPageConfigAndPublicStatus(t *testing.T) {
	h, st := newTestServerWithStore(t)
	cookie := authedClient(t, h)
	ctx := context.Background()

	agentID, err := st.LocalAgentID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	c1, err := st.CreateCheck(ctx, store.CreateCheckInput{
		Name:          "API",
		Type:          models.CheckTypeHTTP,
		Config:        []byte(`{"url":"http://127.0.0.1:9"}`),
		IntervalSec:   60,
		TimeoutMs:     1000,
		FailThreshold: 1,
		AgentIDs:      []int64{agentID},
	})
	if err != nil {
		t.Fatal(err)
	}
	c2, err := st.CreateCheck(ctx, store.CreateCheckInput{
		Name:          "DB",
		Type:          models.CheckTypeTCP,
		Config:        []byte(`{"host":"127.0.0.1","port":9}`),
		IntervalSec:   60,
		TimeoutMs:     1000,
		FailThreshold: 1,
		AgentIDs:      []int64{agentID},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Unauthed admin endpoint rejected.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/status-page", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	// Default config.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/status-page", nil)
	req.AddCookie(&http.Cookie{Name: "status_session", Value: cookie})
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("get status-page status=%d body=%s", rec.Code, rec.Body.String())
	}
	var cfg models.StatusPageConfig
	if err := json.Unmarshal(rec.Body.Bytes(), &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Title != "Status" {
		t.Fatalf("default title = %q", cfg.Title)
	}
	if len(cfg.CheckIDs) != 0 {
		t.Fatalf("expected no checks, got %#v", cfg.CheckIDs)
	}

	// Save config with both checks (order: c2 then c1).
	body := bytes.NewBufferString(
		`{"title":"Acme Status","blurb":"Live health","check_ids":[` + itoa(c2.ID) + `,` + itoa(c1.ID) + `]}`,
	)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/api/status-page", body)
	req.AddCookie(&http.Cookie{Name: "status_session", Value: cookie})
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("put status-page status=%d body=%s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Title != "Acme Status" || cfg.Blurb != "Live health" {
		t.Fatalf("unexpected cfg %#v", cfg)
	}
	if len(cfg.CheckIDs) != 2 || cfg.CheckIDs[0] != c2.ID || cfg.CheckIDs[1] != c1.ID {
		t.Fatalf("check_ids = %#v", cfg.CheckIDs)
	}

	eng := &scheduler.Engine{Store: st}
	now := time.Now().UTC()
	if err := eng.IngestOutcome(ctx, c2.ID, agentID, true, 12, "ok", now); err != nil {
		t.Fatal(err)
	}
	if err := eng.IngestOutcome(ctx, c1.ID, agentID, false, 5, "down", now); err != nil {
		t.Fatal(err)
	}

	// Public endpoint — no auth.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/public/status", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("public status=%d body=%s", rec.Code, rec.Body.String())
	}
	var pub models.PublicStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &pub); err != nil {
		t.Fatal(err)
	}
	if pub.Title != "Acme Status" || pub.Blurb != "Live health" {
		t.Fatalf("public meta title=%q blurb=%q", pub.Title, pub.Blurb)
	}
	if len(pub.Components) != 2 {
		t.Fatalf("components=%d", len(pub.Components))
	}
	if pub.Components[0].Name != "DB" || pub.Components[1].Name != "API" {
		t.Fatalf("component order: %q, %q", pub.Components[0].Name, pub.Components[1].Name)
	}
	if len(pub.Components[0].DayStrip) != 90 {
		t.Fatalf("day strip len=%d", len(pub.Components[0].DayStrip))
	}
	if pub.Overall != models.PublicPartialOutage {
		t.Fatalf("expected partial_outage, got %q (%s)", pub.Overall, pub.OverallLabel)
	}
	if pub.Components[1].Status != models.PublicMajorOutage {
		t.Fatalf("API component status=%q state=%q", pub.Components[1].Status, pub.Components[1].State)
	}
	if len(pub.Incidents) == 0 {
		t.Fatal("expected at least one public incident")
	}
	today := pub.Components[0].DayStrip[len(pub.Components[0].DayStrip)-1]
	if today.Status == models.DayNoData {
		t.Fatalf("expected today's cell to have data, got %#v", today)
	}
}

func TestPublicStatusUnauthenticated(t *testing.T) {
	h := newTestServer(t)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/public/status", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var pub models.PublicStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &pub); err != nil {
		t.Fatal(err)
	}
	if pub.Title == "" {
		t.Fatal("expected title")
	}
	if pub.Components == nil {
		t.Fatal("expected components array")
	}
	if pub.Incidents == nil {
		t.Fatal("expected incidents array")
	}
}
