package statuspage_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/omidfarhang/status-omid-dev/agent/statuspage"
	"github.com/omidfarhang/status-omid-dev/agent/store"
	"github.com/omidfarhang/status-omid-dev/internal/models"
)

func TestStatusPageDisabledByDefault(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	srv := statuspage.New(st, "")
	t.Cleanup(srv.Stop)

	if srv.Listening() {
		t.Fatal("expected listener off by default")
	}
	if err := srv.Apply(models.DefaultAgentStatusPageConfig()); err != nil {
		t.Fatal(err)
	}
	if srv.Listening() {
		t.Fatal("disabled config must not listen")
	}
}

func TestStatusPageServesReadOnly(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	checks := []models.Check{{
		ID: 1, Name: "local-http", Type: models.CheckTypeHTTP,
		ConfigJSON: `{"url":"http://127.0.0.1"}`, IntervalSec: 30, TimeoutMs: 1000,
		CreatedAt: time.Now().UTC(),
	}}
	cfg := models.AgentStatusPageConfig{
		Enabled:    true,
		ListenAddr: "127.0.0.1:0",
		Title:      "Edge Status",
		Blurb:      "local view",
		CheckIDs:   []int64{1},
	}
	if err := st.ApplySnapshot(ctx, 1, checks, cfg, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.InsertResult(ctx, store.Result{
		ID: "r1", CheckID: 1, OK: true, LatencyMs: 12, Message: "ok", CheckedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}

	srv := statuspage.New(st, "https://control.example/")
	t.Cleanup(srv.Stop)
	if err := srv.Apply(cfg); err != nil {
		t.Fatal(err)
	}
	if !srv.Listening() {
		t.Fatal("expected listener")
	}
	base := "http://" + srv.Addr()

	res, err := http.Get(base + "/api/status")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status %d", res.StatusCode)
	}
	var payload models.PublicStatus
	if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if payload.Title != "Edge Status" || len(payload.Components) != 1 {
		t.Fatalf("payload=%#v", payload)
	}
	if payload.Components[0].Status != models.PublicOperational {
		t.Fatalf("component status=%s", payload.Components[0].Status)
	}

	htmlRes, err := http.Get(base + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer htmlRes.Body.Close()
	body, _ := io.ReadAll(htmlRes.Body)
	if htmlRes.StatusCode != http.StatusOK || len(body) < 100 {
		t.Fatalf("html status=%d len=%d", htmlRes.StatusCode, len(body))
	}

	// No control surface: POST must be rejected.
	post, err := http.Post(base+"/api/status", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer post.Body.Close()
	if post.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("want 405, got %d", post.StatusCode)
	}

	cfg.Enabled = false
	if err := srv.Apply(cfg); err != nil {
		t.Fatal(err)
	}
	checkRedirect(t, base+"/api/status?window=7d", "https://control.example/")
	cfg.MainPublicURL = "https://public.example/s/overview"
	if err := srv.Apply(cfg); err != nil {
		t.Fatal(err)
	}
	checkRedirect(t, base+"/", cfg.MainPublicURL)

	cfg.Enabled = true
	if err := srv.Apply(cfg); err != nil {
		t.Fatal(err)
	}
	res, err = http.Get(base + "/")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("after enabling: want 200, got %d", res.StatusCode)
	}
}

func TestDisabledStatusPageStartsFromCachedPublicURL(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	cfg := models.DefaultAgentStatusPageConfig()
	cfg.ListenAddr = "127.0.0.1:0"
	cfg.MainPublicURL = "https://main.example"
	if err := st.ApplySnapshot(ctx, 1, nil, cfg, nil); err != nil {
		t.Fatal(err)
	}
	cached, err := st.StatusPageConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	srv := statuspage.New(st, "")
	t.Cleanup(srv.Stop)
	if err := srv.Apply(cached); err != nil {
		t.Fatal(err)
	}
	checkRedirect(t, "http://"+srv.Addr()+"/", "https://main.example/")
}

func checkRedirect(t *testing.T, endpoint, want string) {
	t.Helper()
	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Timeout:       5 * time.Second,
	}
	res, err := client.Get(endpoint)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if location := res.Header.Get("Location"); res.StatusCode != http.StatusFound || location != want {
		t.Fatalf("redirect = %d %q, want 302 %q", res.StatusCode, location, want)
	}
}
