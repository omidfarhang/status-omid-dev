package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

func TestAlertEventsListAndTestSend(t *testing.T) {
	h, st := newTestServerWithStore(t)
	cookie := authedClient(t, h)
	ctx := context.Background()

	var hits int
	var lastBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		lastBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	body := bytes.NewBufferString(`{"type":"webhook","name":"ops-hook","config":{"url":"` + srv.URL + `","headers":{"X-Custom":"1"}}}`)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/alerts/channels", body)
	addSession(req, cookie)
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create channel status=%d body=%s", rec.Code, rec.Body.String())
	}
	var ch models.AlertChannel
	_ = json.Unmarshal(rec.Body.Bytes(), &ch)

	rule, err := st.CreateAlertRule(ctx, store.CreateAlertRuleInput{
		Name:        "ops-rule",
		Triggers:    []string{models.TriggerDown},
		ChannelIDs:  []int64{ch.ID},
		CooldownSec: 60,
		Enabled:     true,
	})
	if err != nil {
		t.Fatal(err)
	}

	channelID := ch.ID
	ruleID := rule.ID
	if err := st.InsertAlertEvent(ctx, "down:9:1:"+itoa(ruleID)+":"+itoa(channelID), &ruleID, &channelID, "sent", ""); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Millisecond)
	if err := st.InsertAlertEvent(ctx, "down:9:2:"+itoa(ruleID)+":"+itoa(channelID), &ruleID, &channelID, "error", "boom"); err != nil {
		t.Fatal(err)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/alerts/events?limit=10", nil)
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list events status=%d body=%s", rec.Code, rec.Body.String())
	}
	var events []models.AlertEventView
	if err := json.Unmarshal(rec.Body.Bytes(), &events); err != nil {
		t.Fatal(err)
	}
	if len(events) < 2 {
		t.Fatalf("expected >=2 events, got %d", len(events))
	}
	if events[0].Status != "error" {
		t.Fatalf("expected newest error first, got %#v", events[0])
	}
	if events[0].Trigger != "down" {
		t.Fatalf("trigger=%q", events[0].Trigger)
	}
	if events[0].RuleName != "ops-rule" {
		t.Fatalf("rule_name=%q", events[0].RuleName)
	}
	if events[0].ChannelName != "ops-hook" {
		t.Fatalf("channel_name=%q", events[0].ChannelName)
	}
	if events[0].CheckID == nil || *events[0].CheckID != 9 {
		t.Fatalf("check_id=%v", events[0].CheckID)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/alerts/events?status=error", nil)
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("filter status=%d", rec.Code)
	}
	events = nil
	_ = json.Unmarshal(rec.Body.Bytes(), &events)
	if len(events) != 1 || events[0].Status != "error" {
		t.Fatalf("status filter got %#v", events)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/alerts/events?channel_id="+itoa(ch.ID), nil)
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("channel filter status=%d", rec.Code)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/alerts/channels/"+itoa(ch.ID)+"/test", nil)
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("test send status=%d body=%s", rec.Code, rec.Body.String())
	}
	var testRes map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &testRes)
	if testRes["status"] != "sent" {
		t.Fatalf("test res=%#v", testRes)
	}
	if hits < 1 {
		t.Fatal("expected webhook hit from test send")
	}
	var payload map[string]any
	_ = json.Unmarshal(lastBody, &payload)
	if payload["trigger"] != "test" {
		t.Fatalf("payload=%#v", payload)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/alerts/events?status=sent&limit=5", nil)
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	events = nil
	_ = json.Unmarshal(rec.Body.Bytes(), &events)
	foundTest := false
	for _, ev := range events {
		if ev.Trigger == "test" && ev.ChannelID != nil && *ev.ChannelID == ch.ID {
			foundTest = true
			if ev.RuleID != nil {
				t.Fatalf("test event should have null rule_id, got %v", *ev.RuleID)
			}
			break
		}
	}
	if !foundTest {
		t.Fatalf("expected test delivery event in %#v", events)
	}

	// Failing destination still records an error event.
	bad, err := st.CreateAlertChannel(ctx, store.CreateAlertChannelInput{
		Type:   models.AlertChannelWebhook,
		Name:   "bad-hook",
		Config: json.RawMessage(`{"url":"http://127.0.0.1:1/nope"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/alerts/channels/"+itoa(bad.ID)+"/test", nil)
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("bad test status=%d body=%s", rec.Code, rec.Body.String())
	}
	testRes = nil
	_ = json.Unmarshal(rec.Body.Bytes(), &testRes)
	if testRes["status"] != "error" {
		t.Fatalf("expected error status, got %#v", testRes)
	}
	if testRes["detail"] == "" {
		t.Fatal("expected error detail")
	}

	listed, err := st.ListAlertEvents(ctx, store.ListAlertEventsFilter{ChannelID: &bad.ID, Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 || listed[0].Status != "error" {
		t.Fatalf("listed bad events=%#v", listed)
	}
}
