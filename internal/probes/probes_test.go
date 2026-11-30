package probes_test

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/probes"
)

func TestHTTPRunnerOK(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(srv.Close)

	cfg, _ := json.Marshal(probes.HTTPConfig{
		URL:            srv.URL,
		Method:         "GET",
		ExpectedStatus: 200,
		BodyContains:   `"ok":true`,
	})
	out := probes.Run(context.Background(), "http", string(cfg), 2000, 0)
	if !out.OK {
		t.Fatalf("expected ok, got %#v", out)
	}
}

func TestHTTPRunnerBadStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)

	cfg, _ := json.Marshal(probes.HTTPConfig{URL: srv.URL, ExpectedStatus: 200})
	out := probes.Run(context.Background(), "http", string(cfg), 2000, 0)
	if out.OK {
		t.Fatalf("expected failure, got %#v", out)
	}
}

func TestTCPRunner(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()

	_, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatal(err)
	}

	cfg, _ := json.Marshal(probes.TCPConfig{Host: "127.0.0.1", Port: port})
	out := probes.Run(context.Background(), "tcp", string(cfg), 2000, 0)
	if !out.OK {
		t.Fatalf("expected ok, got %#v", out)
	}

	// Closed port should fail.
	_ = ln.Close()
	time.Sleep(20 * time.Millisecond)
	out = probes.Run(context.Background(), "tcp", string(cfg), 200, 0)
	if out.OK {
		t.Fatalf("expected failure after close, got %#v", out)
	}
}
