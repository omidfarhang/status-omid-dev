package probes

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// HTTPConfig is the JSON config for http/https checks.
type HTTPConfig struct {
	URL             string `json:"url"`
	Method          string `json:"method"`
	ExpectedStatus  int    `json:"expected_status"`
	BodyContains    string `json:"body_contains"`
	JSONPath        string `json:"json_path"`
	JSONExpected    string `json:"json_expected"`
	FollowRedirects *bool  `json:"follow_redirects"`
}

// HTTPRunner probes an HTTP(S) endpoint.
type HTTPRunner struct{}

func (HTTPRunner) Run(ctx context.Context, configJSON string, timeout time.Duration) Outcome {
	cfg, err := decodeConfig[HTTPConfig](configJSON)
	if err != nil {
		return Outcome{OK: false, Message: err.Error()}
	}
	cfg.URL = strings.TrimSpace(cfg.URL)
	if cfg.URL == "" {
		return Outcome{OK: false, Message: "url is required"}
	}
	method := strings.ToUpper(strings.TrimSpace(cfg.Method))
	if method == "" {
		method = http.MethodGet
	}
	expected := cfg.ExpectedStatus
	if expected == 0 {
		expected = 200
	}
	follow := true
	if cfg.FollowRedirects != nil {
		follow = *cfg.FollowRedirects
	}

	client := &http.Client{Timeout: timeout}
	if !follow {
		client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		}
	}

	req, err := http.NewRequestWithContext(ctx, method, cfg.URL, nil)
	if err != nil {
		return Outcome{OK: false, Message: fmt.Sprintf("build request: %v", err)}
	}
	req.Header.Set("User-Agent", "status-omid-dev/1.0")

	start := time.Now()
	resp, err := client.Do(req)
	latency := int(time.Since(start).Milliseconds())
	if err != nil {
		return Outcome{OK: false, LatencyMs: latency, Message: err.Error()}
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20)) // 1 MiB cap
	if resp.StatusCode != expected {
		return Outcome{
			OK:        false,
			LatencyMs: latency,
			Message:   fmt.Sprintf("expected status %d, got %d", expected, resp.StatusCode),
		}
	}
	if cfg.BodyContains != "" && !strings.Contains(string(body), cfg.BodyContains) {
		return Outcome{
			OK:        false,
			LatencyMs: latency,
			Message:   fmt.Sprintf("response body missing %q", cfg.BodyContains),
		}
	}
	jsonPath := strings.TrimSpace(cfg.JSONPath)
	if jsonPath != "" {
		if err := MatchJSONPath(body, jsonPath, cfg.JSONExpected); err != nil {
			return Outcome{
				OK:        false,
				LatencyMs: latency,
				Message:   err.Error(),
			}
		}
	}
	return Outcome{
		OK:        true,
		LatencyMs: latency,
		Message:   fmt.Sprintf("HTTP %d", resp.StatusCode),
	}
}
