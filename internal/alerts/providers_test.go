package alerts

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/omidfarhang/status-omid-dev/internal/models"
)

type captured struct {
	path   string
	header http.Header
	body   string
}

func providerServer(t *testing.T, status int, reply string) (*httptest.Server, *captured) {
	t.Helper()
	got := &captured{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		got.path = r.URL.RequestURI()
		got.header = r.Header.Clone()
		got.body = string(raw)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(reply))
	}))
	t.Cleanup(srv.Close)
	return srv, got
}

func downMessage() Message {
	return Message{
		Subject:   "[DOWN] API — timeout",
		Text:      "Trigger: down\nCheck: API (id=7)\ntimeout\n",
		Trigger:   models.TriggerDown,
		CheckID:   7,
		CheckName: "API",
		Summary:   "timeout",
		Payload:   map[string]any{"trigger": models.TriggerDown},
	}
}

func TestSendTelegram(t *testing.T) {
	srv, got := providerServer(t, 200, `{"ok":true}`)
	old := telegramAPIBase
	telegramAPIBase = srv.URL
	t.Cleanup(func() { telegramAPIBase = old })

	cfg := `{"bot_token":"123:abc","chat_id":"-100","message_thread_id":9,"disable_notification":true}`
	if err := Send(context.Background(), models.AlertChannelTelegram, cfg, downMessage()); err != nil {
		t.Fatal(err)
	}
	if got.path != "/bot123:abc/sendMessage" {
		t.Fatalf("path=%s", got.path)
	}
	var body map[string]any
	_ = json.Unmarshal([]byte(got.body), &body)
	if body["chat_id"] != "-100" || body["message_thread_id"] != float64(9) || body["disable_notification"] != true {
		t.Fatalf("body=%v", body)
	}
	if body["text"] != "🚨 [DOWN] API — timeout\n"+downMessage().Text {
		t.Fatalf("text=%v", body["text"])
	}

	recovery := Message{
		Subject: "[RECOVERY] Agent edge — Outbound HTTPS recovered",
		Text:    "Agent: edge (id=7)\nOutbound HTTPS recovered\n",
		Trigger: models.TriggerRecovery,
	}
	if err := Send(context.Background(), models.AlertChannelTelegram, cfg, recovery); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(got.body), &body); err != nil {
		t.Fatal(err)
	}
	if body["text"] != "✅ "+recovery.Subject+"\n"+recovery.Text {
		t.Fatalf("text=%v", body["text"])
	}
}

func TestSendTelegramErrorDoesNotLeakToken(t *testing.T) {
	srv, _ := providerServer(t, 401, `{"ok":false,"description":"Unauthorized"}`)
	old := telegramAPIBase
	telegramAPIBase = srv.URL
	t.Cleanup(func() { telegramAPIBase = old })

	err := Send(context.Background(), models.AlertChannelTelegram, `{"bot_token":"123:secret","chat_id":"1"}`, downMessage())
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("err=%v", err)
	}
	if strings.Contains(err.Error(), "123:secret") {
		t.Fatalf("error leaks token: %v", err)
	}

	telegramAPIBase = "http://127.0.0.1:1"
	err = Send(context.Background(), models.AlertChannelTelegram, `{"bot_token":"123:secret","chat_id":"1"}`, downMessage())
	if err == nil || strings.Contains(err.Error(), "123:secret") {
		t.Fatalf("transport error leaks token: %v", err)
	}
}

func TestSendSlackDiscordTeams(t *testing.T) {
	cases := map[string]string{
		models.AlertChannelSlack:   "text",
		models.AlertChannelDiscord: "content",
		models.AlertChannelTeams:   "attachments",
	}
	for typ, key := range cases {
		srv, got := providerServer(t, 200, "ok")
		cfg, _ := json.Marshal(map[string]string{"webhook_url": srv.URL + "/hook/xyz"})
		if err := Send(context.Background(), typ, string(cfg), downMessage()); err != nil {
			t.Fatalf("%s: %v", typ, err)
		}
		if got.path != "/hook/xyz" {
			t.Fatalf("%s path=%s", typ, got.path)
		}
		var body map[string]any
		_ = json.Unmarshal([]byte(got.body), &body)
		if _, ok := body[key]; !ok {
			t.Fatalf("%s body missing %q: %s", typ, key, got.body)
		}
	}
}

func TestSendPagerDutyTriggerAndResolve(t *testing.T) {
	srv, got := providerServer(t, 202, `{"status":"success"}`)
	old := pagerDutyAPIBase
	pagerDutyAPIBase = srv.URL
	t.Cleanup(func() { pagerDutyAPIBase = old })

	cfg := `{"routing_key":"rk"}`
	if err := Send(context.Background(), models.AlertChannelPagerDuty, cfg, downMessage()); err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	_ = json.Unmarshal([]byte(got.body), &body)
	if body["event_action"] != "trigger" || body["dedup_key"] != "status-check-7" {
		t.Fatalf("body=%v", body)
	}
	if body["payload"].(map[string]any)["severity"] != "critical" {
		t.Fatalf("severity=%v", body["payload"])
	}

	rec := downMessage()
	rec.Trigger = models.TriggerRecovery
	if err := Send(context.Background(), models.AlertChannelPagerDuty, cfg, rec); err != nil {
		t.Fatal(err)
	}
	body = nil
	_ = json.Unmarshal([]byte(got.body), &body)
	if body["event_action"] != "resolve" || body["dedup_key"] != "status-check-7" {
		t.Fatalf("body=%v", body)
	}
}

func TestSendOpsgenieCreateAndClose(t *testing.T) {
	srv, got := providerServer(t, 202, `{}`)
	old := opsgenieAPIBase
	opsgenieAPIBase = srv.URL
	t.Cleanup(func() { opsgenieAPIBase = old })

	cfg := `{"api_key":"key-1"}`
	if err := Send(context.Background(), models.AlertChannelOpsgenie, cfg, downMessage()); err != nil {
		t.Fatal(err)
	}
	if got.path != "/v2/alerts" || got.header.Get("Authorization") != "GenieKey key-1" {
		t.Fatalf("path=%s auth=%s", got.path, got.header.Get("Authorization"))
	}
	var body map[string]any
	_ = json.Unmarshal([]byte(got.body), &body)
	if body["alias"] != "status-check-7" || body["priority"] != "P1" {
		t.Fatalf("body=%v", body)
	}

	rec := downMessage()
	rec.Trigger = models.TriggerRecovery
	if err := Send(context.Background(), models.AlertChannelOpsgenie, cfg, rec); err != nil {
		t.Fatal(err)
	}
	if got.path != "/v2/alerts/status-check-7/close?identifierType=alias" {
		t.Fatalf("path=%s", got.path)
	}
}

func TestSendPushover(t *testing.T) {
	srv, got := providerServer(t, 200, `{"status":1}`)
	old := pushoverAPIBase
	pushoverAPIBase = srv.URL
	t.Cleanup(func() { pushoverAPIBase = old })

	cfg := `{"token":"app","user":"usr","device":"phone","priority":-1}`
	if err := Send(context.Background(), models.AlertChannelPushover, cfg, downMessage()); err != nil {
		t.Fatal(err)
	}
	if got.path != "/1/messages.json" {
		t.Fatalf("path=%s", got.path)
	}
	for _, want := range []string{"token=app", "user=usr", "device=phone", "priority=-1"} {
		if !strings.Contains(got.body, want) {
			t.Fatalf("body %q missing %q", got.body, want)
		}
	}

	srv2, _ := providerServer(t, 200, `{"status":0,"errors":["bad"],"error":"invalid user"}`)
	pushoverAPIBase = srv2.URL
	if err := Send(context.Background(), models.AlertChannelPushover, cfg, downMessage()); err == nil {
		t.Fatal("expected rejection error")
	}
}

func TestSendNtfy(t *testing.T) {
	srv, got := providerServer(t, 200, `{}`)
	cfg, _ := json.Marshal(map[string]any{
		"server_url": srv.URL,
		"topic":      "alerts",
		"token":      "tk_1",
		"tags":       "warning,server",
	})
	if err := Send(context.Background(), models.AlertChannelNtfy, string(cfg), downMessage()); err != nil {
		t.Fatal(err)
	}
	if got.header.Get("Authorization") != "Bearer tk_1" {
		t.Fatalf("auth=%q", got.header.Get("Authorization"))
	}
	var body map[string]any
	_ = json.Unmarshal([]byte(got.body), &body)
	if body["topic"] != "alerts" || body["priority"] != float64(5) {
		t.Fatalf("body=%v", body)
	}
	if tags, _ := body["tags"].([]any); len(tags) != 2 {
		t.Fatalf("tags=%v", body["tags"])
	}

	if err := Send(context.Background(), models.AlertChannelNtfy, `{"server_url":"ftp://x","topic":"a"}`, downMessage()); err == nil {
		t.Fatal("expected invalid server url error")
	}
}

func TestSendUnknownType(t *testing.T) {
	if err := Send(context.Background(), "carrier-pigeon", "{}", downMessage()); err == nil {
		t.Fatal("expected error")
	}
}

func TestRedactAndMergeTelegramSecret(t *testing.T) {
	ch := models.AlertChannel{Type: models.AlertChannelTelegram, ConfigJSON: `{"bot_token":"123:abc","chat_id":"1"}`}
	red := RedactChannelConfig(ch)
	if strings.Contains(red.ConfigJSON, "123:abc") || !strings.Contains(red.ConfigJSON, `"bot_token_set":true`) {
		t.Fatalf("redacted=%s", red.ConfigJSON)
	}
	merged, err := MergeChannelConfig(ch.ConfigJSON, json.RawMessage(`{"bot_token":"","bot_token_set":true,"chat_id":"2"}`), models.AlertChannelTelegram)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	_ = json.Unmarshal(merged, &out)
	if out["bot_token"] != "123:abc" || out["chat_id"] != "2" {
		t.Fatalf("merged=%v", out)
	}
	if _, ok := out["bot_token_set"]; ok {
		t.Fatalf("bot_token_set must not persist: %v", out)
	}
}
