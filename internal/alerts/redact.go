package alerts

import (
	"encoding/json"
	"strings"

	"github.com/omidfarhang/status-omid-dev/internal/models"
)

// RedactChannelConfig returns a copy of the channel with secrets stripped from config_json.
func RedactChannelConfig(ch models.AlertChannel) models.AlertChannel {
	var m map[string]any
	if err := json.Unmarshal([]byte(ch.ConfigJSON), &m); err != nil || m == nil {
		return ch
	}
	switch ch.Type {
	case models.AlertChannelSMTP:
		if _, ok := m["password"]; ok {
			m["password"] = ""
			m["password_set"] = true
		}
	case models.AlertChannelWebhook:
		if headers, ok := m["headers"].(map[string]any); ok {
			for k := range headers {
				lk := strings.ToLower(k)
				if strings.Contains(lk, "authorization") || strings.Contains(lk, "token") || strings.Contains(lk, "secret") {
					headers[k] = "***"
				}
			}
		}
	}
	b, err := json.Marshal(m)
	if err != nil {
		return ch
	}
	ch.ConfigJSON = string(b)
	return ch
}

// MergeChannelConfig merges a partial update into existing config, preserving blank password.
func MergeChannelConfig(existingJSON string, incoming json.RawMessage, typ string) (json.RawMessage, error) {
	var existing map[string]any
	_ = json.Unmarshal([]byte(existingJSON), &existing)
	if existing == nil {
		existing = map[string]any{}
	}
	var patch map[string]any
	if len(incoming) > 0 {
		if err := json.Unmarshal(incoming, &patch); err != nil {
			return nil, err
		}
	}
	for k, v := range patch {
		if typ == models.AlertChannelSMTP && k == "password" {
			if s, ok := v.(string); ok && s == "" {
				continue // keep existing password
			}
		}
		if k == "password_set" {
			continue
		}
		existing[k] = v
	}
	return json.Marshal(existing)
}
