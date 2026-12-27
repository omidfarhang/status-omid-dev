package statuspage

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/omidfarhang/status-omid-dev/agent/store"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	mainstore "github.com/omidfarhang/status-omid-dev/internal/store"
)

// Server serves an optional read-only agent-local status page or redirects to main.
// It never exposes enrollment tokens or admin/control endpoints.
type Server struct {
	Store *store.Store

	fallbackURL string
	redirect    atomic.Pointer[string]
	mu          sync.Mutex
	listenAddr  string
	httpSrv     *http.Server
	listener    net.Listener
	cancel      context.CancelFunc
}

// New creates a status-page controller. fallbackURL is the outbound STATUS_URL, if set.
func New(st *store.Store, fallbackURL string) *Server {
	return &Server{Store: st, fallbackURL: publicPageURL(fallbackURL)}
}

// Apply starts, restarts, or stops the listener based on config.
func (s *Server) Apply(cfg models.AgentStatusPageConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	var redirect *string
	if !cfg.Enabled {
		target := publicPageURL(cfg.MainPublicURL)
		if target == "" {
			target = s.fallbackURL
		}
		if target == "" {
			s.stopLocked()
			return nil
		}
		redirect = &target
	}
	s.redirect.Store(redirect)
	addr := cfg.ListenAddr
	if addr == "" {
		addr = models.DefaultAgentStatusPageConfig().ListenAddr
	}
	if s.httpSrv != nil && s.listenAddr == addr {
		return nil
	}
	s.stopLocked()
	return s.startLocked(addr)
}

func publicPageURL(raw string) string {
	target, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (target.Scheme != "http" && target.Scheme != "https") || target.Hostname() == "" || target.User != nil {
		return ""
	}
	if target.Path == "" {
		target.Path = "/"
	}
	target.RawQuery, target.Fragment, target.RawFragment, target.ForceQuery = "", "", "", false
	return target.String()
}

// Stop shuts down the listener if running.
func (s *Server) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopLocked()
}

// Listening reports whether a status page listener is active.
func (s *Server) Listening() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.listener != nil
}

// Addr returns the bound address when listening.
func (s *Server) Addr() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listener == nil {
		return ""
	}
	return s.listener.Addr().String()
}

func (s *Server) startLocked(addr string) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("status page listen %s: %w", addr, err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/api/status", s.handleAPI)
	mux.HandleFunc("/api/public/status", s.handleAPI)

	ctx, cancel := context.WithCancel(context.Background())
	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if target := s.redirect.Load(); target != nil {
				w.Header().Set("Cache-Control", "no-store")
				http.Redirect(w, r, *target, http.StatusFound)
				return
			}
			mux.ServeHTTP(w, r)
		}),
		ReadHeaderTimeout: 5 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	s.listener = ln
	s.listenAddr = addr
	s.httpSrv = srv
	s.cancel = cancel

	go func() {
		log.Printf("agent status page listening on %s", ln.Addr().String())
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Printf("agent status page: %v", err)
		}
	}()
	return nil
}

func (s *Server) stopLocked() {
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	if s.httpSrv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_ = s.httpSrv.Shutdown(ctx)
		cancel()
		s.httpSrv = nil
	}
	s.listener = nil
	s.listenAddr = ""
}

func (s *Server) handleAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	location, err := mainstore.DisplayLocation(r.URL.Query().Get("timezone"))
	if err != nil {
		http.Error(w, "invalid timezone", http.StatusBadRequest)
		return
	}
	opts := store.PublicStatusOpts{
		Location: location,
		Interval: r.URL.Query().Get("interval"),
		Window:   r.URL.Query().Get("window"),
	}
	if endRaw := r.URL.Query().Get("end"); endRaw != "" {
		if unix, err := strconv.ParseInt(endRaw, 10, 64); err == nil {
			opts.End = time.Unix(unix, 0).UTC()
		} else if t, err := time.Parse(time.RFC3339Nano, endRaw); err == nil {
			opts.End = t.UTC()
		} else if t, err := time.Parse(time.RFC3339, endRaw); err == nil {
			opts.End = t.UTC()
		} else {
			http.Error(w, "invalid end time", http.StatusBadRequest)
			return
		}
	}
	payload, err := s.Store.PublicStatusWithOpts(r.Context(), time.Now().UTC(), opts)
	if err != nil {
		http.Error(w, "failed to load status", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(payload)
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(indexHTML))
}

const indexHTML = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8"/>
<meta name="viewport" content="width=device-width, initial-scale=1"/>
<title>Status</title>
<style>
:root {
  --bg: #f6f4ef; --fg: #1c1917; --muted: #78716c; --ok: #15803d;
  --warn: #b45309; --danger: #b91c1c; --border: #d6d3d1; --card: #fffef9;
  font-family: "IBM Plex Sans", "Segoe UI", sans-serif;
}
@media (prefers-color-scheme: dark) {
  :root {
    --bg: #1c1917; --fg: #fafaf9; --muted: #a8a29e; --ok: #4ade80;
    --warn: #fbbf24; --danger: #f87171; --border: #44403c; --card: #292524;
  }
}
* { box-sizing: border-box; }
body { margin: 0; background: var(--bg); color: var(--fg); }
main { max-width: 720px; margin: 0 auto; padding: 2.5rem 1.25rem 4rem; }
h1 { font-size: 1.75rem; margin: 0 0 .35rem; letter-spacing: -0.02em; }
.blurb, .meta { color: var(--muted); margin: 0 0 1.5rem; }
.banner {
  border: 1px solid var(--border); background: var(--card);
  border-radius: 12px; padding: 1rem 1.25rem; margin-bottom: 1.5rem;
}
.banner strong { display: block; font-size: 1.1rem; }
.row {
  display: flex; align-items: center; justify-content: space-between; gap: 1rem;
  border-bottom: 1px solid var(--border); padding: .85rem 0;
}
.row:last-child { border-bottom: 0; }
.badge { font-size: .8rem; font-weight: 600; }
.strip { display: flex; gap: 1px; margin-top: .45rem; overflow-x: auto; }
.strip span { width: 4px; height: 22px; border-radius: 1px; flex-shrink: 0; background: color-mix(in oklab, var(--muted) 35%, transparent); }
.strip span.ok { background: var(--ok); }
.strip span.warn { background: var(--warn); }
.strip span.bad { background: var(--danger); }
.err { color: var(--danger); }
</style>
</head>
<body>
<main>
  <div id="root"><p class="meta">Loading…</p></div>
</main>
<script>
const color = (s) => ({
  operational: "var(--ok)", degraded: "var(--warn)", maintenance: "var(--warn)",
  partial_outage: "var(--warn)", major_outage: "var(--danger)"
}[s] || "var(--muted)");
const label = (s) => ({
  operational: "Operational", degraded: "Degraded", maintenance: "Maintenance",
  partial_outage: "Partial outage", major_outage: "Major outage", unknown: "No data",
  limited_data: "Limited monitoring data"
}[s] || s);
let pollMs = 30000;
let pollTimer = null;
function setFavicon(url) {
  if (!url) return;
  let link = document.querySelector('link[data-status-favicon]');
  if (!link) {
    link = document.createElement("link");
    link.rel = "icon";
    link.dataset.statusFavicon = "1";
    document.head.appendChild(link);
  }
  link.href = url;
}
function apiURL() {
  const q = new URLSearchParams(location.search);
  const out = new URLSearchParams();
  out.set("timezone", Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC");
  if (q.get("window")) out.set("window", q.get("window"));
  if (q.get("end")) out.set("end", q.get("end"));
  const qs = out.toString();
  return "/api/status" + (qs ? "?" + qs : "");
}
async function load() {
  const root = document.getElementById("root");
  try {
    const res = await fetch(apiURL(), { cache: "no-store" });
    if (!res.ok) throw new Error("status " + res.status);
    const data = await res.json();
    const title = data.title || "Status";
    const brand = data.brand_name || "";
    document.title = brand && brand !== title ? (title + " · " + brand) : title;
    setFavicon(data.favicon_url || "");
    const refresh = (data.settings && data.settings.refresh_interval_sec) || 30;
    if (refresh * 1000 !== pollMs) {
      pollMs = refresh * 1000;
      if (pollTimer) clearInterval(pollTimer);
      pollTimer = setInterval(load, pollMs);
    }
    const stripRow = (name, status, dayStrip) => {
      const cells = (dayStrip || []).map(d => {
        const cls = d.status === "operational" ? "ok" : d.status === "degraded" ? "warn" : d.status === "incident" ? "bad" : "";
        const label = d.date.length === 10 ? new Date(d.date + "T00:00:00").toLocaleDateString() : new Date(d.date).toLocaleString();
        return '<span class="' + cls + '" title="' + escapeHtml(label) + '"></span>';
      }).join("");
      return '<div class="row"><div><div>' + escapeHtml(name) +
        '</div><div class="strip">' + cells + '</div></div>' +
        '<span class="badge" style="color:' + color(status) + '">' + (status === "major_outage" ? "Down" : label(status)) + '</span></div>';
    };
    let body = "";
    const locations = data.locations || [];
    if (locations.length) {
      body = locations.map(loc => {
        const checks = (loc.checks || []).map(c => stripRow(c.name, c.status, c.day_strip)).join("");
        return '<div style="margin-bottom:1.25rem"><div class="row" style="margin-bottom:.5rem"><strong>' +
          escapeHtml(loc.name) + '</strong><span class="badge" style="color:' + color(loc.status) + '">' +
          label(loc.status) + '</span></div>' + (checks || '<p class="meta">No checks.</p>') + '</div>';
      }).join("");
    } else {
      body = (data.components || []).map(c => stripRow(c.name, c.status, c.day_strip)).join("")
        || '<p class="meta">No components configured.</p>';
    }
    const brandLine = brand
      ? '<p class="meta">' + escapeHtml(brand) + ' · agent-local (read-only)</p>'
      : '<p class="meta">Agent-local status (read-only)</p>';
    const logo = data.logo_url
      ? '<img src="' + escapeHtml(data.logo_url) + '" alt="" style="height:2.5rem;width:auto;max-width:12rem;object-fit:contain;margin:0 0 .75rem;display:block"/>'
      : "";
    root.innerHTML =
      brandLine + logo +
      '<h1>' + escapeHtml(title) + '</h1>' +
      (data.blurb ? '<p class="blurb">' + escapeHtml(data.blurb) + '</p>' : '') +
      '<div class="banner" style="border-color:' + color(data.overall) + '"><strong style="color:' +
      color(data.overall) + '">' + escapeHtml(data.overall_label || label(data.overall)) +
      '</strong>' + (data.message ? '<p class="meta" style="margin:.4rem 0 0">' + escapeHtml(data.message) + '</p>' : '') +
      '</div><section>' + body + '</section>';
  } catch (e) {
    root.innerHTML = '<p class="err">Failed to load status.</p>';
  }
}
function escapeHtml(s) {
  return String(s).replace(/[&<>"']/g, (c) => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
}
load();
pollTimer = setInterval(load, pollMs);
</script>
</body>
</html>
`
