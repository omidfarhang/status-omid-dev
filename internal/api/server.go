package api

import (
	"database/sql"
	"io/fs"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/omidfarhang/status-omid-dev/internal/agentws"
	"github.com/omidfarhang/status-omid-dev/internal/auth"
	"github.com/omidfarhang/status-omid-dev/internal/config"
	"github.com/omidfarhang/status-omid-dev/internal/scheduler"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

// Server holds HTTP dependencies.
type Server struct {
	Cfg       config.Config
	DB        *sql.DB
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
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(s.CORS)

	r.Route("/api", func(r chi.Router) {
		r.Get("/setup", s.HandleSetupStatus)
		r.Post("/setup", s.HandleSetup)
		r.Post("/login", s.HandleLogin)
		r.Post("/logout", s.HandleLogout)
		r.Get("/me", s.HandleMe)
		r.Get("/public/status", s.HandlePublicStatus)

		r.Group(func(r chi.Router) {
			r.Use(s.RequireAuth)
			r.Get("/overview", s.HandleOverview)
			r.Get("/settings", s.HandleGetSettings)
			r.Patch("/settings", s.HandlePatchSettings)

			r.Get("/checks", s.HandleListChecks)
			r.Post("/checks", s.HandleCreateCheck)
			r.Get("/checks/{id}", s.HandleGetCheck)
			r.Put("/checks/{id}", s.HandleUpdateCheck)
			r.Delete("/checks/{id}", s.HandleDeleteCheck)
			r.Get("/checks/{id}/results", s.HandleListCheckResults)

			r.Get("/agents", s.HandleListAgents)
			r.Post("/agents", s.HandleCreateAgent)
			r.Get("/agents/{id}", s.HandleGetAgent)
			r.Patch("/agents/{id}", s.HandleUpdateAgent)
			r.Post("/agents/{id}/rotate-token", s.HandleRotateAgentToken)
			r.Delete("/agents/{id}", s.HandleDeleteAgent)
		})
	})

	// Agent control plane (Bearer token; no session cookie).
	r.Route("/agent", func(r chi.Router) {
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
