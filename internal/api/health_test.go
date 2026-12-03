package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/omidfarhang/status-omid-dev/internal/api"
	"github.com/omidfarhang/status-omid-dev/internal/config"
	"github.com/omidfarhang/status-omid-dev/internal/db"
	"github.com/omidfarhang/status-omid-dev/internal/ha"
)

func TestHealthz(t *testing.T) {
	path := filepath.Join(t.TempDir(), "status.db")
	d, err := db.Open("sqlite://" + path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	tr := ha.NewTracker(ha.Options{Enabled: false, InstanceID: "test-node"}, d.Dialect)
	srv := &api.Server{
		Cfg: config.Config{CookieName: "status_session"},
		DB:  d,
		HA:  tr,
	}
	h := srv.NewRouter()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["ok"] != true || body["instance_id"] != "test-node" || body["leader"] != true {
		t.Fatalf("body=%v", body)
	}
	if body["db"] != "ok" {
		t.Fatalf("expected db=ok, body=%v", body)
	}
}

func TestHealthzDBUnavailable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "status.db")
	d, err := db.Open("sqlite://" + path)
	if err != nil {
		t.Fatal(err)
	}
	_ = d.Close()

	tr := ha.NewTracker(ha.Options{Enabled: false, InstanceID: "test-node"}, d.Dialect)
	srv := &api.Server{
		Cfg: config.Config{CookieName: "status_session"},
		DB:  d,
		HA:  tr,
	}
	h := srv.NewRouter()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["ok"] != false || body["db"] != "unavailable" {
		t.Fatalf("body=%v", body)
	}
}
