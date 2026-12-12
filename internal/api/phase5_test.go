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

func authedClient(t *testing.T, h http.Handler) string {
	t.Helper()
	body := bytes.NewBufferString(`{"username":"admin","password":"password1234"}`)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/setup", body)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated && rec.Code != http.StatusConflict {
		// maybe already set up — try login
		body = bytes.NewBufferString(`{"username":"admin","password":"password1234"}`)
		rec = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodPost, "/api/login", body)
		h.ServeHTTP(rec, req)
	}
	cookie := firstCookie(rec, "status_session")
	if cookie == "" {
		t.Fatalf("no session cookie; status=%d body=%s", rec.Code, rec.Body.String())
	}
	return cookie
}

func TestMuteIncidentsAlertsUptimeAPI(t *testing.T) {
	h, st := newTestServerWithStore(t)
	cookie := authedClient(t, h)
	ctx := context.Background()

	agentID, err := st.LocalAgentID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	c, err := st.CreateCheck(ctx, store.CreateCheckInput{
		Name:          "api-check",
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

	until := time.Now().UTC().Add(2 * time.Hour).Format(time.RFC3339)
	body := bytes.NewBufferString(`{"mute_until":"` + until + `"}`)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/checks/"+itoa(c.ID)+"/mute", body)
	addSession(req, cookie)
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("mute status=%d body=%s", rec.Code, rec.Body.String())
	}
	var detail map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &detail)
	checkObj, _ := detail["check"].(map[string]any)
	if checkObj["state"] != "maintenance" {
		t.Fatalf("expected maintenance after mute, got %#v", checkObj["state"])
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodDelete, "/api/checks/"+itoa(c.ID)+"/mute", nil)
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("unmute status=%d body=%s", rec.Code, rec.Body.String())
	}

	body = bytes.NewBufferString(`{"type":"webhook","name":"t","config":{"url":"http://127.0.0.1:1/hook"}}`)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/alerts/channels", body)
	addSession(req, cookie)
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create channel status=%d body=%s", rec.Code, rec.Body.String())
	}
	var ch models.AlertChannel
	_ = json.Unmarshal(rec.Body.Bytes(), &ch)

	body = bytes.NewBufferString(`{"name":"r","triggers":["down","recovery"],"channel_ids":[` + itoa(ch.ID) + `],"cooldown_sec":60,"enabled":true}`)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/alerts/rules", body)
	addSession(req, cookie)
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create rule status=%d body=%s", rec.Code, rec.Body.String())
	}

	eng := &scheduler.Engine{Store: st}
	if err := eng.IngestOutcome(ctx, c.ID, agentID, false, 5, "boom", time.Now().UTC()); err != nil {
		t.Fatal(err)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/incidents", nil)
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list incidents status=%d", rec.Code)
	}
	incs := decodePage[models.Incident](t, rec.Body.Bytes()).Items
	if len(incs) == 0 {
		t.Fatal("expected incidents")
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/incidents/"+itoa(incs[0].ID), nil)
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("get incident status=%d body=%s", rec.Code, rec.Body.String())
	}

	body = bytes.NewBufferString(`{"status":"monitoring","message":"Looking into it"}`)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/incidents/"+itoa(incs[0].ID)+"/updates", body)
	addSession(req, cookie)
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("post incident update status=%d body=%s", rec.Code, rec.Body.String())
	}
	var upd models.IncidentUpdate
	_ = json.Unmarshal(rec.Body.Bytes(), &upd)
	if upd.Status != models.IncidentUpdateMonitoring {
		t.Fatalf("update status=%q", upd.Status)
	}

	updatePath := "/api/incidents/" + itoa(incs[0].ID) + "/updates/"
	mutateUpdate := func(method, path, payload string, wantStatus int) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(method, path, bytes.NewBufferString(payload))
		addSession(request, cookie)
		response := httptest.NewRecorder()
		h.ServeHTTP(response, request)
		if response.Code != wantStatus {
			t.Fatalf("%s %s: status=%d, want %d: %s", method, path, response.Code, wantStatus, response.Body)
		}
		return response
	}
	const editPayload = `{"status":"resolved","message":" Service restored. "}`
	mutateUpdate(http.MethodPut, "/api/incidents/"+itoa(incs[0].ID+1)+"/updates/"+itoa(upd.ID), editPayload, http.StatusNotFound)
	editedResponse := mutateUpdate(http.MethodPut, updatePath+itoa(upd.ID), editPayload, http.StatusOK)
	var edited models.IncidentUpdate
	if err := json.Unmarshal(editedResponse.Body.Bytes(), &edited); err != nil {
		t.Fatal(err)
	}
	if edited.ID != upd.ID || !edited.CreatedAt.Equal(upd.CreatedAt) || edited.Status != models.IncidentUpdateResolved || edited.Message != "Service restored." {
		t.Fatalf("expected edited update at the original timestamp, got %+v", edited)
	}
	timeline, err := st.ListIncidentUpdates(ctx, incs[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(timeline) != 2 || !timeline[0].Automatic || timeline[1].Message != edited.Message {
		t.Fatalf("expected automatic stage and edited update, got %+v", timeline)
	}
	mutateUpdate(http.MethodPut, updatePath+itoa(timeline[0].ID), editPayload, http.StatusNotFound)
	mutateUpdate(http.MethodDelete, updatePath+itoa(timeline[0].ID), "", http.StatusNotFound)
	mutateUpdate(http.MethodDelete, updatePath+itoa(upd.ID), "", http.StatusNoContent)
	remaining, err := st.GetIncidentDetail(ctx, incs[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if remaining.Status != models.IncidentOpen || len(remaining.Updates) != 1 || remaining.Updates[0].ID != timeline[0].ID {
		t.Fatalf("expected the open incident and its original automatic stage, got %+v", remaining)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/overview?window=7d", nil)
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("overview status=%d", rec.Code)
	}
	var ov map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &ov)
	if _, ok := ov["history"]; !ok {
		t.Fatalf("overview missing history: %#v", ov)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/checks/"+itoa(c.ID), nil)
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("check detail status=%d", rec.Code)
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &detail)
	if detail["stats"] == nil {
		t.Fatalf("check detail missing stats")
	}
}

func itoa(id int64) string {
	return jsonNumber(id)
}

func jsonNumber(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}
