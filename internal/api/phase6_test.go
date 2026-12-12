package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/config"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/scheduler"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

func TestStatusPageConfigAndPublicStatus(t *testing.T) {
	h, st := newTestServerWithStore(t)
	cookie := authedClient(t, h)
	ctx := context.Background()

	agentID, err := st.LocalAgentID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	c1, err := st.CreateCheck(ctx, store.CreateCheckInput{
		Name:          "API",
		Type:          models.CheckTypeHTTP,
		Config:        []byte(`{"url":"http://127.0.0.1:9"}`),
		IntervalSec:   60,
		TimeoutMs:     1000,
		FailThreshold: 1,
		AgentIDs:      []int64{agentID},
	})
	if err != nil {
		t.Fatal(err)
	}
	c2, err := st.CreateCheck(ctx, store.CreateCheckInput{
		Name:          "DB",
		Type:          models.CheckTypeTCP,
		Config:        []byte(`{"host":"127.0.0.1","port":9}`),
		IntervalSec:   60,
		TimeoutMs:     1000,
		FailThreshold: 1,
		AgentIDs:      []int64{agentID},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Unauthed admin endpoint rejected.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/status-page", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	// Default config.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/status-page", nil)
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("get status-page status=%d body=%s", rec.Code, rec.Body.String())
	}
	var cfg models.StatusPageConfig
	if err := json.Unmarshal(rec.Body.Bytes(), &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Title != "Status" {
		t.Fatalf("default title = %q", cfg.Title)
	}
	if len(cfg.CheckIDs) != 0 {
		t.Fatalf("expected no checks, got %#v", cfg.CheckIDs)
	}

	// Save config with both checks (order: c2 then c1).
	body := bytes.NewBufferString(
		`{"title":"Acme Status","blurb":"Live health","check_ids":[` + itoa(c2.ID) + `,` + itoa(c1.ID) + `]}`,
	)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/api/status-page", body)
	addSession(req, cookie)
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("put status-page status=%d body=%s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Title != "Acme Status" || cfg.Blurb != "Live health" {
		t.Fatalf("unexpected cfg %#v", cfg)
	}
	if len(cfg.CheckIDs) != 2 || cfg.CheckIDs[0] != c2.ID || cfg.CheckIDs[1] != c1.ID {
		t.Fatalf("check_ids = %#v", cfg.CheckIDs)
	}

	eng := &scheduler.Engine{Store: st}
	now := time.Now().UTC()
	if err := eng.IngestOutcome(ctx, c2.ID, agentID, true, 12, "ok", now); err != nil {
		t.Fatal(err)
	}
	if err := eng.IngestOutcome(ctx, c1.ID, agentID, false, 5, "down", now); err != nil {
		t.Fatal(err)
	}

	// Public endpoint — no auth.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/public/status", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("public status=%d body=%s", rec.Code, rec.Body.String())
	}
	var pub models.PublicStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &pub); err != nil {
		t.Fatal(err)
	}
	if pub.Title != "Acme Status" || pub.Blurb != "Live health" {
		t.Fatalf("public meta title=%q blurb=%q", pub.Title, pub.Blurb)
	}
	if len(pub.Components) != 2 {
		t.Fatalf("components=%d", len(pub.Components))
	}
	if pub.Components[0].Name != "DB" || pub.Components[1].Name != "API" {
		t.Fatalf("component order: %q, %q", pub.Components[0].Name, pub.Components[1].Name)
	}
	if len(pub.Components[0].DayStrip) != 90 {
		t.Fatalf("day strip len=%d", len(pub.Components[0].DayStrip))
	}
	if pub.Overall != models.PublicPartialOutage {
		t.Fatalf("expected partial_outage, got %q (%s)", pub.Overall, pub.OverallLabel)
	}
	if pub.Components[1].Status != models.PublicMajorOutage {
		t.Fatalf("API component status=%q state=%q", pub.Components[1].Status, pub.Components[1].State)
	}
	if len(pub.Incidents) == 0 {
		t.Fatal("expected at least one public incident")
	}
	today := pub.Components[0].DayStrip[len(pub.Components[0].DayStrip)-1]
	if today.Status == models.DayNoData {
		t.Fatalf("expected today's cell to have data, got %#v", today)
	}
}

func TestPublicStatusUnauthenticated(t *testing.T) {
	h := newTestServer(t)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/public/status", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var pub models.PublicStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &pub); err != nil {
		t.Fatal(err)
	}
	if pub.Title == "" {
		t.Fatal("expected title")
	}
	if pub.Components == nil {
		t.Fatal("expected components array")
	}
	if pub.Incidents == nil {
		t.Fatal("expected incidents array")
	}
	if pub.Settings.DefaultInterval == "" || pub.Interval == "" {
		t.Fatalf("expected settings/interval on public payload: %#v", pub.Settings)
	}
}

func TestStatusPageSettingsIntervalAndLocations(t *testing.T) {
	h, st := newTestServerWithStore(t)
	cookie := authedClient(t, h)
	ctx := context.Background()

	localID, err := st.LocalAgentID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	remote, err := st.CreateAgent(ctx, store.CreateAgentInput{Name: "edge-1", ControlDirection: models.ControlDirectionAgentToMain})
	if err != nil {
		t.Fatal(err)
	}
	check, err := st.CreateCheck(ctx, store.CreateCheckInput{
		Name:          "Multi",
		Type:          models.CheckTypeHTTP,
		Config:        []byte(`{"url":"http://127.0.0.1:9"}`),
		IntervalSec:   60,
		TimeoutMs:     1000,
		FailThreshold: 1,
		AgentIDs:      []int64{localID, remote.ID},
	})
	if err != nil {
		t.Fatal(err)
	}

	body := bytes.NewBufferString(`{
		"title":"Locations",
		"blurb":"",
		"check_ids":[` + itoa(check.ID) + `],
		"settings":{
			"refresh_interval_sec":20,
			"default_interval":"1h",
			"allowed_intervals":["1h","1d"],
			"default_window":"24h",
			"allowed_windows":["12h","24h","7d"],
			"groups":[{"id":"edge","name":"Edge","check_ids":[` + itoa(check.ID) + `]}]
		}
	}`)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/status-page", body)
	addSession(req, cookie)
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("put status-page status=%d body=%s", rec.Code, rec.Body.String())
	}
	var cfg models.StatusPageConfig
	if err := json.Unmarshal(rec.Body.Bytes(), &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Settings.RefreshIntervalSec != 20 || cfg.Settings.DefaultInterval != models.StatusInterval1h {
		t.Fatalf("settings=%#v", cfg.Settings)
	}
	if len(cfg.Settings.Groups) != 1 {
		t.Fatalf("groups=%#v", cfg.Settings.Groups)
	}

	now := time.Now().UTC().Truncate(time.Hour)
	eng := &scheduler.Engine{Store: st}
	if err := eng.IngestOutcome(ctx, check.ID, localID, true, 10, "ok", now); err != nil {
		t.Fatal(err)
	}
	if err := eng.IngestOutcome(ctx, check.ID, remote.ID, false, 10, "fail", now); err != nil {
		t.Fatal(err)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/public/status?interval=1h&window=24h", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("public status=%d body=%s", rec.Code, rec.Body.String())
	}
	var pub models.PublicStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &pub); err != nil {
		t.Fatal(err)
	}
	if pub.Interval != models.StatusInterval1h || pub.Window != models.StatusWindow24h {
		t.Fatalf("resolved iv=%s win=%s", pub.Interval, pub.Window)
	}
	if len(pub.Components) != 1 {
		t.Fatalf("components=%d", len(pub.Components))
	}
	n := len(pub.Components[0].DayStrip)
	if n < 20 || n > 25 {
		t.Fatalf("hourly strip len=%d", n)
	}
	if len(pub.Components[0].Agents) < 2 {
		t.Fatalf("expected per-agent views on component, got %#v", pub.Components[0].Agents)
	}
	if len(pub.Locations) != 2 {
		t.Fatalf("expected 2 locations, got %#v", pub.Locations)
	}
	for _, loc := range pub.Locations {
		if len(loc.Checks) != 1 || loc.Checks[0].ID != check.ID {
			t.Fatalf("location %#v missing check", loc)
		}
		if len(loc.Checks[0].DayStrip) < 20 {
			t.Fatalf("location strip too short: %d", len(loc.Checks[0].DayStrip))
		}
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/public/status?window=12h", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("public status=%d body=%s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &pub); err != nil {
		t.Fatal(err)
	}
	if pub.Interval != models.StatusInterval10m || pub.Window != models.StatusWindow12h {
		t.Fatalf("resolved iv=%s win=%s", pub.Interval, pub.Window)
	}
	strip := pub.Components[0].DayStrip
	if len(strip) < 72 || len(strip) > 73 {
		t.Fatalf("10-minute strip len=%d", len(strip))
	}
	found := false
	for _, cell := range strip {
		if cell.Status != models.DayNoData {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("expected probe data in 10-minute strip")
	}

	// Disallowed interval falls back to default.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/public/status?interval=1m&window=6h", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("public status=%d", rec.Code)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &pub); err != nil {
		t.Fatal(err)
	}
	if pub.Interval != models.StatusInterval1h || pub.Window != models.StatusWindow24h {
		t.Fatalf("expected clamp to defaults, got iv=%s win=%s", pub.Interval, pub.Window)
	}
}

func TestPublicStatusLocationsSingleAgent(t *testing.T) {
	h, st := newTestServerWithStore(t)
	cookie := authedClient(t, h)
	ctx := context.Background()

	localID, err := st.LocalAgentID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	check, err := st.CreateCheck(ctx, store.CreateCheckInput{
		Name:          "Solo",
		Type:          models.CheckTypeHTTP,
		Config:        []byte(`{"url":"http://127.0.0.1:9"}`),
		IntervalSec:   60,
		TimeoutMs:     1000,
		FailThreshold: 1,
		AgentIDs:      []int64{localID},
	})
	if err != nil {
		t.Fatal(err)
	}

	body := bytes.NewBufferString(`{
		"title":"Solo page",
		"blurb":"",
		"check_ids":[` + itoa(check.ID) + `],
		"settings":{
			"refresh_interval_sec":30,
			"default_interval":"1d",
			"allowed_intervals":["1d"],
			"default_window":"90d",
			"allowed_windows":["90d"],
			"groups":[]
		}
	}`)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/status-page", body)
	addSession(req, cookie)
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("put status-page status=%d body=%s", rec.Code, rec.Body.String())
	}

	now := time.Now().UTC()
	eng := &scheduler.Engine{Store: st}
	if err := eng.IngestOutcome(ctx, check.ID, localID, true, 10, "ok", now); err != nil {
		t.Fatal(err)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/public/status", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("public status=%d body=%s", rec.Code, rec.Body.String())
	}
	var pub models.PublicStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &pub); err != nil {
		t.Fatal(err)
	}
	if len(pub.Locations) != 1 {
		t.Fatalf("expected 1 location for single agent, got %#v", pub.Locations)
	}
	if len(pub.Locations[0].Checks) != 1 || pub.Locations[0].Checks[0].ID != check.ID {
		t.Fatalf("location checks=%#v", pub.Locations[0].Checks)
	}
	if len(pub.Components[0].Agents) != 1 {
		t.Fatalf("expected component agents even for single assignee, got %#v", pub.Components[0].Agents)
	}
}

func TestPublicHistoryRoutes(t *testing.T) {
	handler, _ := newTestServerWithStore(t)
	for _, test := range []struct {
		path string
		code int
	}{
		{"/api/public/history?preview=true", http.StatusOK},
		{"/api/public/history/default?date=2026-06-15", http.StatusOK},
		{"/api/public/history?offset=7", http.StatusOK},
		{"/api/public/history?date=2026-02-30", http.StatusBadRequest},
		{"/api/public/history?offset=-7", http.StatusBadRequest},
		{"/api/public/history/missing-page", http.StatusNotFound},
	} {
		t.Run(test.path, func(t *testing.T) {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, test.path, nil))
			if response.Code != test.code {
				t.Fatalf("got %d, want %d: %s", response.Code, test.code, response.Body)
			}
		})
	}
}

func TestMultiStatusPagesAPI(t *testing.T) {
	// Honor X-Forwarded-Host only from TRUSTED_PROXIES peers (loopback here).
	h, _ := newTestServerWithCfg(t, config.Config{
		TrustedProxies: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")},
	})
	cookie := authedClient(t, h)

	body := bytes.NewBufferString(`{
		"slug":"payments",
		"title":"Payments",
		"blurb":"Card rails",
		"custom_host":"pay-status.example.com",
		"logo_url":"https://cdn.example.com/logo.png",
		"favicon_url":"https://cdn.example.com/favicon.ico",
		"check_ids":[],
		"settings":{"refresh_interval_sec":30,"default_interval":"1d","allowed_intervals":["1d"],"default_window":"90d","allowed_windows":["90d"],"groups":[]}
	}`)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/status-pages", body)
	addSession(req, cookie)
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", rec.Code, rec.Body.String())
	}
	var created models.StatusPageConfig
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Slug != "payments" || created.CustomHost != "pay-status.example.com" {
		t.Fatalf("created=%#v", created)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/status-pages", nil)
	addSession(req, cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list status=%d", rec.Code)
	}
	list := decodePage[models.StatusPageConfig](t, rec.Body.Bytes()).Items
	if len(list) < 2 {
		t.Fatalf("expected >=2 pages, got %d", len(list))
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/public/status/payments", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("public by slug status=%d body=%s", rec.Code, rec.Body.String())
	}
	var pub models.PublicStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &pub); err != nil {
		t.Fatal(err)
	}
	if pub.Title != "Payments" || pub.Slug != "payments" || pub.LogoURL == "" {
		t.Fatalf("public=%#v", pub)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/public/status", nil)
	req.Host = "pay-status.example.com"
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("public by host status=%d", rec.Code)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &pub); err != nil {
		t.Fatal(err)
	}
	if pub.ID != created.ID {
		t.Fatalf("host resolved id=%d want %d", pub.ID, created.ID)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/public/status", nil)
	req.RemoteAddr = "127.0.0.1:12345"
	req.Header.Set("X-Forwarded-Host", "pay-status.example.com")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("public by xfh status=%d", rec.Code)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &pub); err != nil {
		t.Fatal(err)
	}
	if pub.ID != created.ID {
		t.Fatalf("xfh resolved id=%d want %d", pub.ID, created.ID)
	}
}
