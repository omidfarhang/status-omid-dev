package probes_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/omidfarhang/status-omid-dev/internal/probes"
)

func TestChainRunnerMultiStepExtract(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Session", "sess-abc")
		_, _ = w.Write([]byte(`{"token":"tok-123","ok":true}`))
	})
	mux.HandleFunc("/me", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok-123" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Header.Get("X-Session") != "sess-abc" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":42,"name":"alice"}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cfg := probes.ChainConfig{
		Steps: []probes.ChainStep{
			{
				Name:           "login",
				Method:         "POST",
				URL:            srv.URL + "/login",
				ExpectedStatus: 200,
				JSONPath:       "$.ok",
				JSONExpected:   "true",
				Extract: []probes.ChainExtract{
					{Name: "token", From: "json_path", Path: "$.token"},
					{Name: "session", From: "header", Path: "X-Session"},
				},
			},
			{
				Name:   "me",
				Method: "GET",
				URL:    srv.URL + "/me",
				Headers: map[string]string{
					"Authorization": "Bearer {{token}}",
					"X-Session":     "{{session}}",
				},
				ExpectedStatus: 200,
				JSONPath:       "$.id",
				JSONExpected:   "42",
			},
		},
	}
	raw, _ := json.Marshal(cfg)
	out := probes.Run(context.Background(), "http_chain", string(raw), 5000, 0)
	if !out.OK {
		t.Fatalf("expected ok, got %#v", out)
	}
	var msg probes.ChainResultMessage
	if err := json.Unmarshal([]byte(out.Message), &msg); err != nil {
		t.Fatalf("message json: %v (%s)", err, out.Message)
	}
	if len(msg.Steps) != 2 {
		t.Fatalf("steps = %d", len(msg.Steps))
	}
	if !msg.Steps[0].OK || !msg.Steps[1].OK {
		t.Fatalf("step results: %#v", msg.Steps)
	}
}

func TestChainRunnerFailsOnBadStep(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)

	cfg := probes.ChainConfig{
		Steps: []probes.ChainStep{
			{Name: "a", URL: srv.URL, ExpectedStatus: 200},
			{Name: "b", URL: srv.URL + "/never", ExpectedStatus: 200},
		},
	}
	raw, _ := json.Marshal(cfg)
	out := probes.Run(context.Background(), "http_chain", string(raw), 2000, 0)
	if out.OK {
		t.Fatalf("expected failure, got %#v", out)
	}
	var msg probes.ChainResultMessage
	if err := json.Unmarshal([]byte(out.Message), &msg); err != nil {
		t.Fatalf("message json: %v", err)
	}
	if len(msg.Steps) != 1 {
		t.Fatalf("expected stop after first step, got %d steps", len(msg.Steps))
	}
	if msg.Steps[0].OK {
		t.Fatal("step 0 should fail")
	}
}

func TestChainRunnerUndefinedVar(t *testing.T) {
	cfg := probes.ChainConfig{
		Steps: []probes.ChainStep{
			{
				Name: "only",
				URL:  "https://example.com/{{missing}}",
			},
		},
	}
	if err := probes.ValidateChainConfig(&cfg); err == nil {
		t.Fatal("expected validation error for undefined var")
	}
}

func TestValidateChainConfigLimits(t *testing.T) {
	steps := make([]probes.ChainStep, probes.ChainMaxSteps+1)
	for i := range steps {
		steps[i] = probes.ChainStep{URL: "https://example.com/"}
	}
	err := probes.ValidateChainConfig(&probes.ChainConfig{Steps: steps})
	if err == nil || !strings.Contains(err.Error(), "at most") {
		t.Fatalf("expected max steps error, got %v", err)
	}

	err = probes.ValidateChainConfig(&probes.ChainConfig{Steps: nil})
	if err == nil {
		t.Fatal("expected empty steps error")
	}

	err = probes.ValidateChainConfig(&probes.ChainConfig{
		Steps: []probes.ChainStep{{URL: "ftp://example.com/"}},
	})
	if err == nil || !strings.Contains(err.Error(), "http") {
		t.Fatalf("expected scheme error, got %v", err)
	}
}

func TestChainSubstituteInBody(t *testing.T) {
	var gotBody string
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":"abc"}`))
	})
	mux.HandleFunc("/echo", func(w http.ResponseWriter, r *http.Request) {
		buf := make([]byte, 64)
		n, _ := r.Body.Read(buf)
		gotBody = string(buf[:n])
		w.WriteHeader(http.StatusOK)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cfg := probes.ChainConfig{
		Steps: []probes.ChainStep{
			{
				URL: srv.URL + "/token",
				Extract: []probes.ChainExtract{
					{Name: "id", From: "json_path", Path: "$.id"},
				},
			},
			{
				Method: "POST",
				URL:    srv.URL + "/echo",
				Body:   `{"ref":"{{id}}"}`,
				Headers: map[string]string{
					"Content-Type": "application/json",
				},
			},
		},
	}
	raw, _ := json.Marshal(cfg)
	out := probes.Run(context.Background(), "http_chain", string(raw), 3000, 0)
	if !out.OK {
		t.Fatalf("expected ok, got %#v", out)
	}
	if !strings.Contains(gotBody, "abc") {
		t.Fatalf("body = %q", gotBody)
	}
}
