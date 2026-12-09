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
	for _, field := range models.AlertChannelSecretFields(ch.Type) {
		if v, ok := m[field]; ok {
			if s, _ := v.(string); s != "" {
				m[field] = ""
				m[field+"_set"] = true
			}
		}
	}
	if ch.Type == models.AlertChannelWebhook {
		if headers, ok := m["headers"].(map[string]any); ok {
			for k := range headers {
				if models.SensitiveWebhookHeader(k) {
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

// MergeChannelConfig merges a partial update into existing config, preserving blank password
// and redacted ("***") sensitive webhook headers.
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
		if strings.HasSuffix(k, "_set") && isSecretField(typ, strings.TrimSuffix(k, "_set")) {
			continue
		}
		if isSecretField(typ, k) {
			if s, ok := v.(string); ok && (s == "" || s == "***") {
				continue // keep existing secret
			}
		}
		if typ == models.AlertChannelWebhook && k == "headers" {
			merged, ok := mergeWebhookHeaders(existing["headers"], v)
			if ok {
				existing["headers"] = merged
				continue
			}
		}
		existing[k] = v
	}
	return json.Marshal(existing)
}

func isSecretField(typ, field string) bool {
	for _, f := range models.AlertChannelSecretFields(typ) {
		if f == field {
			return true
		}
	}
	return false
}

func mergeWebhookHeaders(existingAny, patchAny any) (map[string]any, bool) {
	patchHeaders, ok := patchAny.(map[string]any)
	if !ok {
		return nil, false
	}
	existingHeaders, _ := existingAny.(map[string]any)
	if existingHeaders == nil {
		existingHeaders = map[string]any{}
	}
	merged := make(map[string]any, len(patchHeaders))
	for hk, hv := range patchHeaders {
		s, _ := hv.(string)
		if models.SensitiveWebhookHeader(hk) && (s == "" || s == "***") {
			if old, ok := existingHeaders[hk]; ok {
				merged[hk] = old
			}
			continue
		}
		merged[hk] = hv
	}
	return merged, true
}
