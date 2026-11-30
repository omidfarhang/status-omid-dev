package probes

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// Sandbox limits for http_chain checks (no arbitrary code execution).
const (
	ChainMaxSteps          = 10
	ChainMaxResponseBytes  = 1 << 20 // 1 MiB
	ChainMaxRequestBody    = 64 << 10 // 64 KiB
	ChainMaxHeaders        = 32
	ChainMaxHeaderNameLen  = 128
	ChainMaxHeaderValueLen = 8 << 10 // 8 KiB
	ChainMaxVarNameLen     = 64
	ChainMaxVarValueLen    = 8 << 10
	ChainMaxExtracts       = 16
	ChainMaxURLLen         = 2048
)

var (
	chainVarNameRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	chainVarRefRe  = regexp.MustCompile(`\{\{\s*([A-Za-z_][A-Za-z0-9_]*)\s*\}\}`)
)

// ChainConfig is the JSON config for http_chain checks.
type ChainConfig struct {
	Steps           []ChainStep `json:"steps"`
	FollowRedirects *bool       `json:"follow_redirects"`
	// MaxResponseBytes caps body read per step (default/hard cap ChainMaxResponseBytes).
	MaxResponseBytes int `json:"max_response_bytes"`
}

// ChainStep is one request → assert → extract stage.
type ChainStep struct {
	Name           string            `json:"name"`
	Method         string            `json:"method"`
	URL            string            `json:"url"`
	Headers        map[string]string `json:"headers"`
	Body           string            `json:"body"`
	ExpectedStatus int               `json:"expected_status"`
	BodyContains   string            `json:"body_contains"`
	JSONPath       string            `json:"json_path"`
	JSONExpected   string            `json:"json_expected"`
	Extract        []ChainExtract    `json:"extract"`
	// TimeoutMs optionally caps this step; overall check timeout still applies.
	TimeoutMs int `json:"timeout_ms"`
}

// ChainExtract captures a value into a named variable for later steps.
type ChainExtract struct {
	Name string `json:"name"`
	// From is "json_path" or "header".
	From string `json:"from"`
	// Path is a JSON path (for json_path) or response header name (for header).
	Path string `json:"path"`
}

// ChainStepResult is one step's outcome (embedded in the overall message JSON).
type ChainStepResult struct {
	Name      string `json:"name"`
	OK        bool   `json:"ok"`
	LatencyMs int    `json:"latency_ms"`
	Status    int    `json:"status,omitempty"`
	Message   string `json:"message"`
}

// ChainResultMessage is serialized into Outcome.Message for UI per-step display.
type ChainResultMessage struct {
	Summary string            `json:"summary"`
	Steps   []ChainStepResult `json:"steps"`
}

// ChainRunner executes ordered HTTP steps with extract → substitute.
type ChainRunner struct{}

func (ChainRunner) Run(ctx context.Context, configJSON string, timeout time.Duration) Outcome {
	cfg, err := decodeConfig[ChainConfig](configJSON)
	if err != nil {
		return Outcome{OK: false, Message: err.Error()}
	}
	if err := ValidateChainConfig(&cfg); err != nil {
		return Outcome{OK: false, Message: err.Error()}
	}

	follow := true
	if cfg.FollowRedirects != nil {
		follow = *cfg.FollowRedirects
	}
	maxBody := cfg.MaxResponseBytes
	if maxBody <= 0 || maxBody > ChainMaxResponseBytes {
		maxBody = ChainMaxResponseBytes
	}

	client := &http.Client{Timeout: timeout}
	if !follow {
		client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		}
	}

	vars := map[string]string{}
	stepResults := make([]ChainStepResult, 0, len(cfg.Steps))
	startAll := time.Now()

	for i, step := range cfg.Steps {
		if err := ctx.Err(); err != nil {
			sr := ChainStepResult{
				Name:    stepDisplayName(step, i),
				OK:      false,
				Message: err.Error(),
			}
			stepResults = append(stepResults, sr)
			return chainOutcome(false, startAll, stepResults, fmt.Sprintf("step %d aborted: %v", i+1, err))
		}

		stepCtx := ctx
		cancel := func() {}
		if step.TimeoutMs > 0 {
			stepCtx, cancel = context.WithTimeout(ctx, time.Duration(step.TimeoutMs)*time.Millisecond)
		}
		sr := runChainStep(stepCtx, client, step, i, vars, maxBody)
		cancel()
		stepResults = append(stepResults, sr)
		if !sr.OK {
			return chainOutcome(false, startAll, stepResults, fmt.Sprintf("step %d/%d %s failed: %s", i+1, len(cfg.Steps), sr.Name, sr.Message))
		}
	}

	return chainOutcome(true, startAll, stepResults, fmt.Sprintf("%d/%d steps ok", len(cfg.Steps), len(cfg.Steps)))
}

func chainOutcome(ok bool, start time.Time, steps []ChainStepResult, summary string) Outcome {
	msg := ChainResultMessage{Summary: summary, Steps: steps}
	b, err := json.Marshal(msg)
	if err != nil {
		return Outcome{OK: ok, LatencyMs: int(time.Since(start).Milliseconds()), Message: summary}
	}
	return Outcome{
		OK:        ok,
		LatencyMs: int(time.Since(start).Milliseconds()),
		Message:   string(b),
	}
}

func runChainStep(ctx context.Context, client *http.Client, step ChainStep, idx int, vars map[string]string, maxBody int) ChainStepResult {
	name := stepDisplayName(step, idx)
	urlStr, err := substituteVars(step.URL, vars)
	if err != nil {
		return ChainStepResult{Name: name, OK: false, Message: err.Error()}
	}
	urlStr = strings.TrimSpace(urlStr)
	if err := validateChainURL(urlStr); err != nil {
		return ChainStepResult{Name: name, OK: false, Message: err.Error()}
	}

	method := strings.ToUpper(strings.TrimSpace(step.Method))
	if method == "" {
		method = http.MethodGet
	}
	expected := step.ExpectedStatus
	if expected == 0 {
		expected = 200
	}

	bodyStr, err := substituteVars(step.Body, vars)
	if err != nil {
		return ChainStepResult{Name: name, OK: false, Message: err.Error()}
	}
	if len(bodyStr) > ChainMaxRequestBody {
		return ChainStepResult{Name: name, OK: false, Message: fmt.Sprintf("request body exceeds %d bytes", ChainMaxRequestBody)}
	}

	var bodyReader io.Reader
	if bodyStr != "" && method != http.MethodGet && method != http.MethodHead {
		bodyReader = strings.NewReader(bodyStr)
	}

	req, err := http.NewRequestWithContext(ctx, method, urlStr, bodyReader)
	if err != nil {
		return ChainStepResult{Name: name, OK: false, Message: fmt.Sprintf("build request: %v", err)}
	}
	req.Header.Set("User-Agent", "status-omid-dev/1.0")
	for k, v := range step.Headers {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		sv, err := substituteVars(v, vars)
		if err != nil {
			return ChainStepResult{Name: name, OK: false, Message: fmt.Sprintf("header %q: %v", k, err)}
		}
		req.Header.Set(k, sv)
	}

	start := time.Now()
	resp, err := client.Do(req)
	latency := int(time.Since(start).Milliseconds())
	if err != nil {
		return ChainStepResult{Name: name, OK: false, LatencyMs: latency, Message: err.Error()}
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, int64(maxBody)+1))
	if len(body) > maxBody {
		return ChainStepResult{
			Name:      name,
			OK:        false,
			LatencyMs: latency,
			Status:    resp.StatusCode,
			Message:   fmt.Sprintf("response body exceeds %d bytes", maxBody),
		}
	}

	if resp.StatusCode != expected {
		return ChainStepResult{
			Name:      name,
			OK:        false,
			LatencyMs: latency,
			Status:    resp.StatusCode,
			Message:   fmt.Sprintf("expected status %d, got %d", expected, resp.StatusCode),
		}
	}
	if step.BodyContains != "" && !bytes.Contains(body, []byte(step.BodyContains)) {
		return ChainStepResult{
			Name:      name,
			OK:        false,
			LatencyMs: latency,
			Status:    resp.StatusCode,
			Message:   fmt.Sprintf("response body missing %q", step.BodyContains),
		}
	}
	jsonPath := strings.TrimSpace(step.JSONPath)
	if jsonPath != "" {
		if err := MatchJSONPath(body, jsonPath, step.JSONExpected); err != nil {
			return ChainStepResult{
				Name:      name,
				OK:        false,
				LatencyMs: latency,
				Status:    resp.StatusCode,
				Message:   err.Error(),
			}
		}
	}

	for _, ex := range step.Extract {
		val, err := extractChainValue(ex, body, resp.Header)
		if err != nil {
			return ChainStepResult{
				Name:      name,
				OK:        false,
				LatencyMs: latency,
				Status:    resp.StatusCode,
				Message:   fmt.Sprintf("extract %q: %v", ex.Name, err),
			}
		}
		if len(val) > ChainMaxVarValueLen {
			return ChainStepResult{
				Name:      name,
				OK:        false,
				LatencyMs: latency,
				Status:    resp.StatusCode,
				Message:   fmt.Sprintf("extract %q: value exceeds %d bytes", ex.Name, ChainMaxVarValueLen),
			}
		}
		vars[ex.Name] = val
	}

	return ChainStepResult{
		Name:      name,
		OK:        true,
		LatencyMs: latency,
		Status:    resp.StatusCode,
		Message:   fmt.Sprintf("HTTP %d", resp.StatusCode),
	}
}

func extractChainValue(ex ChainExtract, body []byte, hdr http.Header) (string, error) {
	from := strings.ToLower(strings.TrimSpace(ex.From))
	path := strings.TrimSpace(ex.Path)
	switch from {
	case "json_path":
		if path == "" {
			return "", fmt.Errorf("path is required")
		}
		var doc any
		if err := json.Unmarshal(body, &doc); err != nil {
			return "", fmt.Errorf("response is not JSON: %w", err)
		}
		val, err := EvalJSONPath(doc, path)
		if err != nil {
			return "", err
		}
		if val == nil {
			return "", fmt.Errorf("json_path %q is null", path)
		}
		return jsonValueString(val), nil
	case "header":
		if path == "" {
			return "", fmt.Errorf("header name is required")
		}
		v := hdr.Get(path)
		if v == "" {
			return "", fmt.Errorf("header %q missing", path)
		}
		return v, nil
	default:
		return "", fmt.Errorf("from must be json_path or header")
	}
}

func substituteVars(s string, vars map[string]string) (string, error) {
	if s == "" || !strings.Contains(s, "{{") {
		return s, nil
	}
	var missing []string
	out := chainVarRefRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := chainVarRefRe.FindStringSubmatch(m)
		if len(sub) < 2 {
			return m
		}
		name := sub[1]
		v, ok := vars[name]
		if !ok {
			missing = append(missing, name)
			return m
		}
		return v
	})
	if len(missing) > 0 {
		return "", fmt.Errorf("undefined variable %q", missing[0])
	}
	return out, nil
}

func stepDisplayName(step ChainStep, idx int) string {
	if n := strings.TrimSpace(step.Name); n != "" {
		return n
	}
	return fmt.Sprintf("step_%d", idx+1)
}

func validateChainURL(raw string) error {
	if raw == "" {
		return fmt.Errorf("url is required")
	}
	if len(raw) > ChainMaxURLLen {
		return fmt.Errorf("url exceeds %d characters", ChainMaxURLLen)
	}
	lower := strings.ToLower(raw)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		return fmt.Errorf("url must be http or https")
	}
	return nil
}

// ValidateChainConfig checks sandbox and structural rules (used by store + runner).
func ValidateChainConfig(cfg *ChainConfig) error {
	if cfg == nil {
		return fmt.Errorf("config is required")
	}
	if len(cfg.Steps) == 0 {
		return fmt.Errorf("at least one step is required")
	}
	if len(cfg.Steps) > ChainMaxSteps {
		return fmt.Errorf("at most %d steps allowed", ChainMaxSteps)
	}
	if cfg.MaxResponseBytes < 0 {
		return fmt.Errorf("max_response_bytes must be >= 0")
	}
	if cfg.MaxResponseBytes > ChainMaxResponseBytes {
		return fmt.Errorf("max_response_bytes must be <= %d", ChainMaxResponseBytes)
	}

	seenNames := map[string]struct{}{}
	for i, step := range cfg.Steps {
		if err := validateChainStep(step, i, seenNames); err != nil {
			return err
		}
	}
	return nil
}

func validateChainStep(step ChainStep, idx int, declaredVars map[string]struct{}) error {
	prefix := fmt.Sprintf("step %d", idx+1)
	url := strings.TrimSpace(step.URL)
	if url == "" {
		return fmt.Errorf("%s: url is required", prefix)
	}
	if len(url) > ChainMaxURLLen {
		return fmt.Errorf("%s: url exceeds %d characters", prefix, ChainMaxURLLen)
	}
	// Allow {{vars}} in URL; only validate scheme when no template.
	if !strings.Contains(url, "{{") {
		if err := validateChainURL(url); err != nil {
			return fmt.Errorf("%s: %w", prefix, err)
		}
	} else if err := validateTemplateRefs(url, prefix+" url", declaredVars); err != nil {
		return err
	}

	method := strings.ToUpper(strings.TrimSpace(step.Method))
	if method == "" {
		method = http.MethodGet
	}
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch,
		http.MethodDelete, http.MethodHead, http.MethodOptions:
	default:
		return fmt.Errorf("%s: method %q not allowed", prefix, method)
	}

	if step.ExpectedStatus < 0 || step.ExpectedStatus > 999 {
		return fmt.Errorf("%s: expected_status must be 0-999", prefix)
	}
	if step.TimeoutMs < 0 {
		return fmt.Errorf("%s: timeout_ms must be >= 0", prefix)
	}
	if len(step.Body) > ChainMaxRequestBody {
		return fmt.Errorf("%s: body exceeds %d bytes", prefix, ChainMaxRequestBody)
	}
	if err := validateTemplateRefs(step.Body, prefix+" body", declaredVars); err != nil {
		return err
	}

	if len(step.Headers) > ChainMaxHeaders {
		return fmt.Errorf("%s: at most %d headers allowed", prefix, ChainMaxHeaders)
	}
	for k, v := range step.Headers {
		k = strings.TrimSpace(k)
		if k == "" {
			return fmt.Errorf("%s: empty header name", prefix)
		}
		if len(k) > ChainMaxHeaderNameLen {
			return fmt.Errorf("%s: header name too long", prefix)
		}
		if len(v) > ChainMaxHeaderValueLen {
			return fmt.Errorf("%s: header %q value too long", prefix, k)
		}
		if err := validateTemplateRefs(v, prefix+" header "+k, declaredVars); err != nil {
			return err
		}
	}

	if len(step.Extract) > ChainMaxExtracts {
		return fmt.Errorf("%s: at most %d extracts allowed", prefix, ChainMaxExtracts)
	}
	for j, ex := range step.Extract {
		name := strings.TrimSpace(ex.Name)
		if name == "" {
			return fmt.Errorf("%s extract %d: name is required", prefix, j+1)
		}
		if len(name) > ChainMaxVarNameLen {
			return fmt.Errorf("%s extract %q: name too long", prefix, name)
		}
		if !chainVarNameRe.MatchString(name) {
			return fmt.Errorf("%s extract %q: name must be [A-Za-z_][A-Za-z0-9_]*", prefix, name)
		}
		from := strings.ToLower(strings.TrimSpace(ex.From))
		switch from {
		case "json_path", "header":
		default:
			return fmt.Errorf("%s extract %q: from must be json_path or header", prefix, name)
		}
		if strings.TrimSpace(ex.Path) == "" {
			return fmt.Errorf("%s extract %q: path is required", prefix, name)
		}
		declaredVars[name] = struct{}{}
	}
	return nil
}

func validateTemplateRefs(s, label string, declared map[string]struct{}) error {
	if s == "" || !strings.Contains(s, "{{") {
		return nil
	}
	matches := chainVarRefRe.FindAllStringSubmatch(s, -1)
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		name := m[1]
		if _, ok := declared[name]; !ok {
			return fmt.Errorf("%s: undefined variable %q (extract it in an earlier step)", label, name)
		}
	}
	// Detect broken braces that look like templates but didn't match.
	if strings.Count(s, "{{") != strings.Count(s, "}}") {
		return fmt.Errorf("%s: unmatched {{ }} template braces", label)
	}
	return nil
}
