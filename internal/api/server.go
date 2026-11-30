package api

import (
	"database/sql"
	"io/fs"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/omidfarhang/status-omid-dev/internal/auth"
	"github.com/omidfarhang/status-omid-dev/internal/config"
)

// Server holds HTTP dependencies.
type Server struct {
	Cfg    config.Config
	DB     *sql.DB
	Auth   *auth.Store
	WebFS  fs.FS // dist contents (index.html at root)
}

// NewRouter builds the chi router for API + SPA.
func (s *Server) NewRouter() http.Handler {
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
		})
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
