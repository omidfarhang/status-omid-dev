package alerts

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
)

// Provider API bases are variables so tests can point them at a local server.
var (
	telegramAPIBase  = "https://api.telegram.org"
	pagerDutyAPIBase = "https://events.pagerduty.com"
	opsgenieAPIBase  = "https://api.opsgenie.com"
	pushoverAPIBase  = "https://api.pushover.net"
)

var providerHTTPClient = &http.Client{Timeout: 15 * time.Second}

// Send delivers a message through the configured channel type.
func Send(ctx context.Context, typ, configJSON string, msg Message) error {
	switch typ {
	case models.AlertChannelSMTP:
		return SendSMTP(ctx, configJSON, msg.Subject, msg.Text)
	case models.AlertChannelWebhook:
		return SendWebhook(ctx, configJSON, msg.Payload)
	case models.AlertChannelTelegram:
		return sendTelegram(ctx, configJSON, msg)
	case models.AlertChannelSlack:
		return sendSlack(ctx, configJSON, msg)
	case models.AlertChannelDiscord:
		return sendDiscord(ctx, configJSON, msg)
	case models.AlertChannelTeams:
		return sendTeams(ctx, configJSON, msg)
	case models.AlertChannelPagerDuty:
		return sendPagerDuty(ctx, configJSON, msg)
	case models.AlertChannelOpsgenie:
		return sendOpsgenie(ctx, configJSON, msg)
	case models.AlertChannelPushover:
		return sendPushover(ctx, configJSON, msg)
	case models.AlertChannelNtfy:
		return sendNtfy(ctx, configJSON, msg)
	default:
		return fmt.Errorf("unknown channel type %q", typ)
	}
}

func notificationTitle(msg Message) string {
	var icon string
	switch msg.Trigger {
	case models.TriggerDown, models.TriggerSSLCrit:
		icon = "🚨"
	case models.TriggerMinor, models.TriggerSSLWarn:
		icon = "⚠️"
	case models.TriggerRecovery:
		icon = "✅"
	case "test":
		icon = "🧪"
	default:
		return msg.Subject
	}
	return icon + " " + msg.Subject
}

type TelegramConfig struct {
	BotToken            string `json:"bot_token"`
	ChatID              string `json:"chat_id"`
	MessageThreadID     int64  `json:"message_thread_id"`
	DisableNotification bool   `json:"disable_notification"`
}

func sendTelegram(ctx context.Context, configJSON string, msg Message) error {
	var cfg TelegramConfig
	if err := json.Unmarshal([]byte(configJSON), &cfg); err != nil {
		return fmt.Errorf("invalid telegram config: %w", err)
	}
	cfg.BotToken = strings.TrimSpace(cfg.BotToken)
	cfg.ChatID = strings.TrimSpace(cfg.ChatID)
	if cfg.BotToken == "" {
		return fmt.Errorf("telegram bot token is required")
	}
	if cfg.ChatID == "" {
		return fmt.Errorf("telegram chat id is required")
	}
	payload := map[string]any{
		"chat_id":                  cfg.ChatID,
		"text":                     truncateRunes(notificationTitle(msg)+"\n"+msg.Text, 4096),
		"disable_web_page_preview": true,
		"disable_notification":     cfg.DisableNotification,
	}
	if cfg.MessageThreadID > 0 {
		payload["message_thread_id"] = cfg.MessageThreadID
	}
	endpoint := telegramAPIBase + "/bot" + cfg.BotToken + "/sendMessage"
	if _, err := doJSON(ctx, "telegram", endpoint, nil, payload); err != nil {
		return err
	}
	return nil
}

type chatWebhookConfig struct {
	WebhookURL string `json:"webhook_url"`
	Channel    string `json:"channel"`
}

func sendSlack(ctx context.Context, configJSON string, msg Message) error {
	var cfg chatWebhookConfig
	if err := json.Unmarshal([]byte(configJSON), &cfg); err != nil {
		return fmt.Errorf("invalid slack config: %w", err)
	}
	cfg.WebhookURL = strings.TrimSpace(cfg.WebhookURL)
	if cfg.WebhookURL == "" {
		return fmt.Errorf("slack webhook url is required")
	}
	payload := map[string]any{"text": truncateRunes(notificationTitle(msg)+"\n"+msg.Text, 3900)}
	if channel := strings.TrimSpace(cfg.Channel); channel != "" {
		payload["channel"] = channel
	}
	_, err := doJSON(ctx, "slack", cfg.WebhookURL, nil, payload)
	return err
}

func sendDiscord(ctx context.Context, configJSON string, msg Message) error {
	var cfg chatWebhookConfig
	if err := json.Unmarshal([]byte(configJSON), &cfg); err != nil {
		return fmt.Errorf("invalid discord config: %w", err)
	}
	cfg.WebhookURL = strings.TrimSpace(cfg.WebhookURL)
	if cfg.WebhookURL == "" {
		return fmt.Errorf("discord webhook url is required")
	}
	payload := map[string]any{"content": truncateRunes(notificationTitle(msg)+"\n"+msg.Text, 1900)}
	_, err := doJSON(ctx, "discord", cfg.WebhookURL, nil, payload)
	return err
}

func sendTeams(ctx context.Context, configJSON string, msg Message) error {
	var cfg chatWebhookConfig
	if err := json.Unmarshal([]byte(configJSON), &cfg); err != nil {
		return fmt.Errorf("invalid teams config: %w", err)
	}
	cfg.WebhookURL = strings.TrimSpace(cfg.WebhookURL)
	if cfg.WebhookURL == "" {
		return fmt.Errorf("teams webhook url is required")
	}
	card := map[string]any{
		"$schema": "http://adaptivecards.io/schemas/adaptive-card.json",
		"type":    "AdaptiveCard",
		"version": "1.2",
		"body": []any{
			map[string]any{
				"type": "TextBlock",
				"text": truncateRunes("**"+notificationTitle(msg)+"**\n\n"+msg.Text, 24000),
				"wrap": true,
			},
		},
	}
	payload := map[string]any{
		"type": "message",
		"attachments": []any{
			map[string]any{
				"contentType": "application/vnd.microsoft.card.adaptive",
				"contentUrl":  nil,
				"content":     card,
			},
		},
	}
	_, err := doJSON(ctx, "teams", cfg.WebhookURL, nil, payload)
	return err
}

type PagerDutyConfig struct {
	RoutingKey string `json:"routing_key"`
	Severity   string `json:"severity"`
	Region     string `json:"region"`
}

func sendPagerDuty(ctx context.Context, configJSON string, msg Message) error {
	var cfg PagerDutyConfig
	if err := json.Unmarshal([]byte(configJSON), &cfg); err != nil {
		return fmt.Errorf("invalid pagerduty config: %w", err)
	}
	cfg.RoutingKey = strings.TrimSpace(cfg.RoutingKey)
	if cfg.RoutingKey == "" {
		return fmt.Errorf("pagerduty routing key is required")
	}
	dedupKey := fmt.Sprintf("status-check-%d", msg.CheckID)
	if msg.CorrelationKey != "" {
		dedupKey = msg.CorrelationKey
	} else if msg.Trigger == "test" || msg.CheckID == 0 {
		dedupKey = fmt.Sprintf("status-test-%d", time.Now().UnixNano())
	}
	payload := map[string]any{
		"routing_key": cfg.RoutingKey,
		"dedup_key":   dedupKey,
	}
	if msg.Trigger == models.TriggerRecovery {
		payload["event_action"] = "resolve"
	} else {
		payload["event_action"] = "trigger"
		payload["payload"] = map[string]any{
			"summary":  truncateRunes(msg.Subject, 1024),
			"source":   "status",
			"severity": pagerDutySeverity(cfg.Severity, msg.Trigger),
			"custom_details": map[string]any{
				"check_id":   msg.CheckID,
				"check_name": msg.CheckName,
				"trigger":    msg.Trigger,
				"message":    msg.Text,
			},
		}
	}
	base := pagerDutyAPIBase
	if strings.EqualFold(strings.TrimSpace(cfg.Region), "eu") {
		base = "https://events.eu.pagerduty.com"
	}
	_, err := doJSON(ctx, "pagerduty", base+"/v2/enqueue", nil, payload)
	return err
}

func pagerDutySeverity(configured, trigger string) string {
	switch configured {
	case "critical", "error", "warning", "info":
		return configured
	}
	switch trigger {
	case models.TriggerDown, models.TriggerSSLCrit:
		return "critical"
	case models.TriggerSSLWarn:
		return "warning"
	default:
		return "info"
	}
}

type OpsgenieConfig struct {
	APIKey   string `json:"api_key"`
	Priority string `json:"priority"`
	Region   string `json:"region"`
}

func sendOpsgenie(ctx context.Context, configJSON string, msg Message) error {
	var cfg OpsgenieConfig
	if err := json.Unmarshal([]byte(configJSON), &cfg); err != nil {
		return fmt.Errorf("invalid opsgenie config: %w", err)
	}
	cfg.APIKey = strings.TrimSpace(cfg.APIKey)
	if cfg.APIKey == "" {
		return fmt.Errorf("opsgenie api key is required")
	}
	base := opsgenieAPIBase
	if strings.EqualFold(strings.TrimSpace(cfg.Region), "eu") {
		base = "https://api.eu.opsgenie.com"
	}
	headers := map[string]string{"Authorization": "GenieKey " + cfg.APIKey}
	alias := fmt.Sprintf("status-check-%d", msg.CheckID)
	if msg.CorrelationKey != "" {
		alias = msg.CorrelationKey
	} else if msg.Trigger == "test" || msg.CheckID == 0 {
		alias = fmt.Sprintf("status-test-%d", time.Now().UnixNano())
	}
	if msg.Trigger == models.TriggerRecovery {
		endpoint := base + "/v2/alerts/" + url.PathEscape(alias) + "/close?identifierType=alias"
		_, err := doJSON(ctx, "opsgenie", endpoint, headers, map[string]any{"source": "status"})
		return err
	}
	payload := map[string]any{
		"message":     truncateRunes(msg.Subject, 130),
		"alias":       alias,
		"description": truncateRunes(msg.Text, 15000),
		"source":      "status",
		"priority":    opsgeniePriority(cfg.Priority, msg.Trigger),
		"details": map[string]string{
			"check_id":   strconv.FormatInt(msg.CheckID, 10),
			"check_name": msg.CheckName,
			"trigger":    msg.Trigger,
		},
	}
	_, err := doJSON(ctx, "opsgenie", base+"/v2/alerts", headers, payload)
	return err
}

func opsgeniePriority(configured, trigger string) string {
	switch configured {
	case "P1", "P2", "P3", "P4", "P5":
		return configured
	}
	switch trigger {
	case models.TriggerDown, models.TriggerSSLCrit:
		return "P1"
	case models.TriggerSSLWarn:
		return "P2"
	default:
		return "P3"
	}
}

type PushoverConfig struct {
	Token    string `json:"token"`
	User     string `json:"user"`
	Device   string `json:"device"`
	Sound    string `json:"sound"`
	Priority *int   `json:"priority"`
}

func sendPushover(ctx context.Context, configJSON string, msg Message) error {
	var cfg PushoverConfig
	if err := json.Unmarshal([]byte(configJSON), &cfg); err != nil {
		return fmt.Errorf("invalid pushover config: %w", err)
	}
	cfg.Token = strings.TrimSpace(cfg.Token)
	cfg.User = strings.TrimSpace(cfg.User)
	if cfg.Token == "" {
		return fmt.Errorf("pushover token is required")
	}
	if cfg.User == "" {
		return fmt.Errorf("pushover user key is required")
	}
	priority := 0
	if cfg.Priority != nil {
		priority = *cfg.Priority
	} else if msg.Trigger == models.TriggerDown || msg.Trigger == models.TriggerSSLCrit {
		priority = 1
	}
	form := url.Values{
		"token":    {cfg.Token},
		"user":     {cfg.User},
		"title":    {truncateRunes(notificationTitle(msg), 250)},
		"message":  {truncateRunes(msg.Text, 1024)},
		"priority": {strconv.Itoa(priority)},
	}
	if cfg.Device != "" {
		form.Set("device", cfg.Device)
	}
	if cfg.Sound != "" {
		form.Set("sound", cfg.Sound)
	}
	body, err := doForm(ctx, "pushover", pushoverAPIBase+"/1/messages.json", form)
	if err != nil {
		return err
	}
	var res struct {
		Status int    `json:"status"`
		Error  string `json:"error"`
	}
	_ = json.Unmarshal(body, &res)
	if res.Status != 1 {
		return fmt.Errorf("pushover rejected the notification: %s", truncateRunes(res.Error, 200))
	}
	return nil
}

type NtfyConfig struct {
	ServerURL string `json:"server_url"`
	Topic     string `json:"topic"`
	Token     string `json:"token"`
	Priority  *int   `json:"priority"`
	Tags      string `json:"tags"`
}

func sendNtfy(ctx context.Context, configJSON string, msg Message) error {
	var cfg NtfyConfig
	if err := json.Unmarshal([]byte(configJSON), &cfg); err != nil {
		return fmt.Errorf("invalid ntfy config: %w", err)
	}
	cfg.ServerURL = strings.TrimRight(strings.TrimSpace(cfg.ServerURL), "/")
	if cfg.ServerURL == "" {
		cfg.ServerURL = "https://ntfy.sh"
	}
	u, err := url.Parse(cfg.ServerURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("ntfy server url must be an http(s) url")
	}
	cfg.Topic = strings.TrimSpace(cfg.Topic)
	if cfg.Topic == "" {
		return fmt.Errorf("ntfy topic is required")
	}
	priority := 3
	if cfg.Priority != nil {
		priority = *cfg.Priority
	} else {
		switch msg.Trigger {
		case models.TriggerDown, models.TriggerSSLCrit:
			priority = 5
		case models.TriggerSSLWarn:
			priority = 4
		case models.TriggerRecovery:
			priority = 2
		}
	}
	payload := map[string]any{
		"topic":    cfg.Topic,
		"title":    truncateRunes(notificationTitle(msg), 250),
		"message":  truncateRunes(msg.Text, 4000),
		"priority": priority,
	}
	if tags := strings.TrimSpace(cfg.Tags); tags != "" {
		payload["tags"] = strings.Split(tags, ",")
	}
	var headers map[string]string
	if token := strings.TrimSpace(cfg.Token); token != "" {
		headers = map[string]string{"Authorization": "Bearer " + token}
	}
	_, err = doJSON(ctx, "ntfy", cfg.ServerURL+"/", headers, payload)
	return err
}

func doJSON(ctx context.Context, name, endpoint string, headers map[string]string, payload any) ([]byte, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, requestError(name, err)
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	return doRequest(name, req)
}

func doForm(ctx context.Context, name, endpoint string, form url.Values) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, requestError(name, err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return doRequest(name, req)
}

func doRequest(name string, req *http.Request) ([]byte, error) {
	res, err := providerHTTPClient.Do(req)
	if err != nil {
		return nil, requestError(name, err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		detail := truncateRunes(strings.TrimSpace(string(body)), 200)
		if detail == "" {
			return body, fmt.Errorf("%s returned status %d", name, res.StatusCode)
		}
		return body, fmt.Errorf("%s returned status %d: %s", name, res.StatusCode, detail)
	}
	return body, nil
}

// requestError drops the URL from *url.Error so tokens embedded in webhook paths are never logged.
func requestError(name string, err error) error {
	var uerr *url.Error
	if errors.As(err, &uerr) {
		err = uerr.Err
	}
	return fmt.Errorf("%s request failed: %w", name, err)
}

func truncateRunes(s string, n int) string {
	if n <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
