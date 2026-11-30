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
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

func TestMaintenanceWindowsAPI(t *testing.T) {
	h, st := newTestServerWithStore(t)
	cookie := authedClient(t, h)
	ctx := context.Background()

	agentID, err := st.LocalAgentID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	c, err := st.CreateCheck(ctx, store.CreateCheckInput{
		Name: "mw-check", Type: models.CheckTypeHTTP,
		Config: []byte(`{"url":"http://127.0.0.1:9"}`),
		IntervalSec: 60, TimeoutMs: 1000, FailThreshold: 1, AgentIDs: []int64{agentID},
	})
	if err != nil {
		t.Fatal(err)
	}

	starts := time.Now().UTC().Add(-30 * time.Minute).Format(time.RFC3339)
	ends := time.Now().UTC().Add(90 * time.Minute).Format(time.RFC3339)
	body := bytes.NewBufferString(`{
		"title":"DB upgrade",
		"description":"planned",
		"starts_at":"` + starts + `",
		"ends_at":"` + ends + `",
		"timezone":"UTC",
		"recurrence":"",
		"enabled":true,
		"check_ids":[` + itoa(c.ID) + `]
	}`)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/maintenance-windows", body)
	req.AddCookie(&http.Cookie{Name: "status_session", Value: cookie})
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", rec.Code, rec.Body.String())
	}
	var win models.MaintenanceWindow
	if err := json.Unmarshal(rec.Body.Bytes(), &win); err != nil {
		t.Fatal(err)
	}
	if !win.Active || win.Title != "DB upgrade" {
		t.Fatalf("window %#v", win)
	}

	detail, err := st.GetCheck(ctx, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.State != models.StateMaintenance {
		t.Fatalf("state=%s want maintenance", detail.State)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/maintenance-windows", nil)
	req.AddCookie(&http.Cookie{Name: "status_session", Value: cookie})
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list status=%d", rec.Code)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodDelete, "/api/maintenance-windows/"+itoa(win.ID), nil)
	req.AddCookie(&http.Cookie{Name: "status_session", Value: cookie})
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete status=%d body=%s", rec.Code, rec.Body.String())
	}
}
