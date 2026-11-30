package api

import (
	"io/fs"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/omidfarhang/status-omid-dev/internal/agentws"
	"github.com/omidfarhang/status-omid-dev/internal/auth"
	"github.com/omidfarhang/status-omid-dev/internal/config"
	"github.com/omidfarhang/status-omid-dev/internal/db"
	"github.com/omidfarhang/status-omid-dev/internal/logutil"
	"github.com/omidfarhang/status-omid-dev/internal/scheduler"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

// Server holds HTTP dependencies.
type Server struct {
	Cfg       config.Config
	DB        *db.DB
	Auth      *auth.Store
	Store     *store.Store
	Scheduler *scheduler.Engine
	AgentHub  *agentws.Hub
	WebFS     fs.FS // dist contents (index.html at root)
}

// NewRouter builds the chi router for API + SPA.
func (s *Server) NewRouter() http.Handler {
	if s.Store == nil && s.DB != nil {
		s.Store = &store.Store{DB: s.DB}
	}

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(scrubbingRequestLogger)
	r.Use(middleware.Recoverer)
	r.Use(s.CORS)

	r.Route("/api", func(r chi.Router) {
		// Auth bootstrap/login share one per-IP limiter (architecture security requirement).
		authLimit := RateLimit(20, time.Minute)
		r.With(authLimit).Get("/setup", s.HandleSetupStatus)
		r.With(authLimit).Post("/setup", s.HandleSetup)
		r.With(authLimit).Post("/login", s.HandleLogin)
		r.Post("/logout", s.HandleLogout)
		r.Get("/me", s.HandleMe)
		r.Get("/public/status", s.HandlePublicStatus)

		r.Group(func(r chi.Router) {
			r.Use(s.RequireAuth)
			r.Get("/overview", s.HandleOverview)
			r.Get("/settings", s.HandleGetSettings)
			r.Patch("/settings", s.HandlePatchSettings)
			r.Post("/me/password", s.HandleChangePassword)

			r.Get("/checks", s.HandleListChecks)
			r.Post("/checks", s.HandleCreateCheck)
			r.Get("/checks/{id}", s.HandleGetCheck)
			r.Put("/checks/{id}", s.HandleUpdateCheck)
			r.Delete("/checks/{id}", s.HandleDeleteCheck)
			r.Get("/checks/{id}/results", s.HandleListCheckResults)
			r.Post("/checks/{id}/mute", s.HandleMuteCheck)
			r.Delete("/checks/{id}/mute", s.HandleUnmuteCheck)

			r.Get("/agents", s.HandleListAgents)
			r.Post("/agents", s.HandleCreateAgent)
			r.Get("/agents/{id}", s.HandleGetAgent)
			r.Patch("/agents/{id}", s.HandleUpdateAgent)
			r.Post("/agents/{id}/rotate-token", s.HandleRotateAgentToken)
			r.Get("/agents/{id}/status-page", s.HandleGetAgentStatusPage)
			r.Put("/agents/{id}/status-page", s.HandlePutAgentStatusPage)
			r.Delete("/agents/{id}", s.HandleDeleteAgent)

			r.Get("/incidents", s.HandleListIncidents)
			r.Get("/incidents/{id}", s.HandleGetIncident)
			r.Post("/incidents/{id}/updates", s.HandlePostIncidentUpdate)

			r.Get("/alerts/channels", s.HandleListAlertChannels)
			r.Post("/alerts/channels", s.HandleCreateAlertChannel)
			r.Get("/alerts/channels/{id}", s.HandleGetAlertChannel)
			r.Put("/alerts/channels/{id}", s.HandleUpdateAlertChannel)
			r.Delete("/alerts/channels/{id}", s.HandleDeleteAlertChannel)

			r.Get("/alerts/rules", s.HandleListAlertRules)
			r.Post("/alerts/rules", s.HandleCreateAlertRule)
			r.Get("/alerts/rules/{id}", s.HandleGetAlertRule)
			r.Put("/alerts/rules/{id}", s.HandleUpdateAlertRule)
			r.Delete("/alerts/rules/{id}", s.HandleDeleteAlertRule)

			r.Get("/status-page", s.HandleGetStatusPage)
			r.Put("/status-page", s.HandlePutStatusPage)
		})
	})

	// Agent control plane (Bearer token; no session cookie). Rate-limited per IP.
	r.Route("/agent", func(r chi.Router) {
		r.Use(RateLimit(300, time.Minute))
		r.Group(func(r chi.Router) {
			r.Use(s.RequireAgentAuth)
			r.Get("/config", s.HandleAgentConfig)
			r.Post("/results", s.HandleAgentResults)
			r.Post("/heartbeat", s.HandleAgentHeartbeat)
		})
		if s.AgentHub != nil {
			r.Get("/ws", (&agentws.Handler{
				Hub:       s.AgentHub,
				Store:     s.Store,
				Scheduler: s.Scheduler,
			}).ServeHTTP)
		}
	})

	if s.WebFS != nil {
		r.Handle("/*", spaHandler(s.WebFS))
	} else {
		r.Get("/*", func(w http.ResponseWriter, r *http.Request) {
			writeError(w, http.StatusServiceUnavailable, "web UI not embedded; build the SPA first")
		})
	}

	return r
}

// scrubbingRequestLogger is like chi's Logger but redacts tokens/passwords in the URI.
func scrubbingRequestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		start := time.Now()
		defer func() {
			uri := logutil.Scrub(r.RequestURI)
			log.Printf(`"%s %s" %s %d %dB in %s`,
				r.Method, uri, r.RemoteAddr, ww.Status(), ww.BytesWritten(), time.Since(start))
		}()
		next.ServeHTTP(ww, r)
	})
}

func spaHandler(webFS fs.FS) http.Handler {
	fileServer := http.FileServer(http.FS(webFS))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path == "" {
			path = "index.html"
		}
		// Try exact file; fall back to index.html for SPA routes.
		if f, err := webFS.Open(path); err == nil {
			_ = f.Close()
			fileServer.ServeHTTP(w, r)
			return
		}
		http.ServeFileFS(w, r, webFS, "index.html")
	})
}
