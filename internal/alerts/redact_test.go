package alerts_test

import (
	"encoding/json"
	"testing"

	"github.com/omidfarhang/status-omid-dev/internal/alerts"
	"github.com/omidfarhang/status-omid-dev/internal/models"
)

func TestMergeChannelConfigPreservesRedactedWebhookHeaders(t *testing.T) {
	existing := `{"url":"https://hooks.example/x","headers":{"Authorization":"Bearer secret","X-Custom":"plain"}}`
	patch, _ := json.Marshal(map[string]any{
		"url": "https://hooks.example/y",
		"headers": map[string]string{
			"Authorization": "***",
			"X-Custom":      "updated",
		},
	})
	merged, err := alerts.MergeChannelConfig(existing, patch, models.AlertChannelWebhook)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(merged, &out); err != nil {
		t.Fatal(err)
	}
	if out["url"] != "https://hooks.example/y" {
		t.Fatalf("url=%v", out["url"])
	}
	headers, _ := out["headers"].(map[string]any)
	if headers["Authorization"] != "Bearer secret" {
		t.Fatalf("Authorization=%v, want preserved secret", headers["Authorization"])
	}
	if headers["X-Custom"] != "updated" {
		t.Fatalf("X-Custom=%v", headers["X-Custom"])
	}
}

func TestMergeChannelConfigBlankSensitiveHeaderKeepsExisting(t *testing.T) {
	existing := `{"url":"https://hooks.example/x","headers":{"X-Api-Token":"tok-1"}}`
	patch, _ := json.Marshal(map[string]any{
		"headers": map[string]string{
			"X-Api-Token": "",
		},
	})
	merged, err := alerts.MergeChannelConfig(existing, patch, models.AlertChannelWebhook)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	_ = json.Unmarshal(merged, &out)
	headers, _ := out["headers"].(map[string]any)
	if headers["X-Api-Token"] != "tok-1" {
		t.Fatalf("X-Api-Token=%v", headers["X-Api-Token"])
	}
}

func TestMergeChannelConfigDropsRemovedHeaders(t *testing.T) {
	existing := `{"url":"https://hooks.example/x","headers":{"Authorization":"Bearer secret","X-Keep":"1"}}`
	patch, _ := json.Marshal(map[string]any{
		"headers": map[string]string{
			"Authorization": "***",
		},
	})
	merged, err := alerts.MergeChannelConfig(existing, patch, models.AlertChannelWebhook)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	_ = json.Unmarshal(merged, &out)
	headers, _ := out["headers"].(map[string]any)
	if headers["Authorization"] != "Bearer secret" {
		t.Fatalf("Authorization=%v", headers["Authorization"])
	}
	if _, ok := headers["X-Keep"]; ok {
		t.Fatalf("expected X-Keep removed, got %#v", headers)
	}
}
