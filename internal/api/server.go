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
	"github.com/omidfarhang/status-omid-dev/internal/ha"
	"github.com/omidfarhang/status-omid-dev/internal/logutil"
	"github.com/omidfarhang/status-omid-dev/internal/media"
	"github.com/omidfarhang/status-omid-dev/internal/scheduler"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

// Server holds HTTP dependencies.
type Server struct {
	Cfg       config.Config
	DB        *db.DB
	Auth      *auth.Store
	Store     *store.Store
	Media     *media.Store
	Scheduler *scheduler.Engine
	AgentHub  *agentws.Hub
	HA        *ha.Tracker
	OIDC      *auth.OIDCManager
	SAML      *auth.SAMLManager
	WebFS     fs.FS // dist contents (index.html at root)

	loginLockout *accountLockout
}

// NewRouter builds the chi router for API + SPA.
func (s *Server) NewRouter() http.Handler {
	if s.Store == nil && s.DB != nil {
		s.Store = &store.Store{DB: s.DB}
	}

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	// Only honor X-Forwarded-* / X-Real-IP from TRUSTED_PROXIES peers (CIDR allowlist).
	r.Use(StripUntrustedForwardedHeaders(s.Cfg.TrustedProxies))
	r.Use(ClientIPMiddleware(s.Cfg.TrustedProxies))
	r.Use(scrubbingRequestLogger)
	r.Use(middleware.Recoverer)
	r.Use(SecurityHeaders)
	r.Use(s.CORS)
	r.Use(s.CSRF)

	if s.loginLockout == nil {
		s.loginLockout = newAccountLockout(loginAccountMaxFails, loginAccountLockWindow)
	}
	if s.OIDC == nil {
		s.OIDC = auth.NewOIDCManager(s.Auth)
	}
	if s.SAML == nil {
		s.SAML = auth.NewSAMLManager()
	}

	r.Get("/healthz", s.HandleHealthz)

	r.Route("/api", func(r chi.Router) {
		// Auth bootstrap/login share one per-IP limiter (architecture security requirement).
		authLimit := RateLimit(20, time.Minute)
		r.Get("/health", s.HandleHealthz)
		r.With(authLimit).Get("/setup", s.HandleSetupStatus)
		r.With(authLimit).Post("/setup", s.HandleSetup)
		r.With(authLimit).Post("/login", s.HandleLogin)
		r.With(authLimit).Post("/login/mfa/totp", s.HandleMFAVerifyTOTP)
		r.With(authLimit).Post("/login/mfa/webauthn/begin", s.HandleWebAuthnLoginBegin)
		r.With(authLimit).Post("/login/mfa/webauthn/finish", s.HandleWebAuthnLoginFinish)
		r.Post("/logout", s.HandleLogout)
		r.Get("/me", s.HandleMe)
		// Public status is polled by browsers; per-IP limit stops abuse without blocking normal refresh.
		publicStatusLimit := RateLimit(publicStatusRateLimit, time.Minute)
		r.With(publicStatusLimit).Get("/public/status", s.HandlePublicStatus)
		r.With(publicStatusLimit).Get("/public/status/{slug}", s.HandlePublicStatusBySlug)
		r.With(publicStatusLimit).Get("/public/history", s.HandlePublicHistory)
		r.With(publicStatusLimit).Get("/public/history/{slug}", s.HandlePublicHistory)
		r.With(publicStatusLimit).Get("/public/incident/{id}", s.HandlePublicIncident)
		r.Get("/public/branding", s.HandlePublicBranding)
		r.Get("/auth/sso", s.HandleSSOStatus)
		r.With(authLimit).Get("/auth/oidc/start", s.HandleOIDCStart)
		r.With(authLimit).Get("/auth/oidc/callback", s.HandleOIDCCallback)
		r.Get("/auth/saml/metadata", s.HandleSAMLMetadata)
		r.With(authLimit).Get("/auth/saml/login", s.HandleSAMLLogin)
		r.With(authLimit).Post("/auth/saml/acs", s.HandleSAMLACS)

		r.Group(func(r chi.Router) {
			r.Use(s.RequireAuth)

			// Read-only for admin + viewer.
			r.Get("/overview", s.HandleOverview)
			r.Get("/monitoring", s.handleMonitoring)
			r.Get("/settings", s.HandleGetSettings)
			r.Get("/checks", s.HandleListChecks)
			r.Get("/checks/{id}", s.HandleGetCheck)
			r.Get("/checks/{id}/results", s.HandleListCheckResults)
			r.Get("/agents", s.HandleListAgents)
			r.Get("/agents/{id}", s.HandleGetAgent)
			r.Get("/agents/{id}/status-page", s.HandleGetAgentStatusPage)
			r.Get("/incidents", s.HandleListIncidents)
			r.Get("/incidents/{id}", s.HandleGetIncident)
			r.Get("/alerts/channels", s.HandleListAlertChannels)
			r.Get("/alerts/channels/{id}", s.HandleGetAlertChannel)
			r.Get("/alerts/rules", s.HandleListAlertRules)
			r.Get("/alerts/rules/{id}", s.HandleGetAlertRule)
			r.Get("/alerts/events", s.HandleListAlertEvents)
			r.Get("/maintenance-windows", s.HandleListMaintenanceWindows)
			r.Get("/maintenance-windows/{id}", s.HandleGetMaintenanceWindow)
			r.Get("/status-page", s.HandleGetStatusPage)
			r.Get("/status-pages", s.HandleListStatusPages)
			r.Get("/status-pages/{id}", s.HandleGetStatusPageByID)
			r.Get("/teams", s.HandleListTeams)
			r.Get("/teams/{id}", s.HandleGetTeam)
			r.Get("/users/{id}", s.HandleGetUser)

			// Self-service (any authenticated role; password only when local hash exists).
			r.Patch("/me", s.HandleUpdateMe)
			r.Post("/me/password", s.HandleChangePassword)
			r.Get("/me/2fa", s.HandleGetMFAStatus)
			r.Post("/me/2fa/totp/begin", s.HandleTOTPBegin)
			r.Post("/me/2fa/totp/confirm", s.HandleTOTPConfirm)
			r.Post("/me/2fa/totp/disable", s.HandleTOTPDisable)
			r.Post("/me/2fa/recovery-codes", s.HandleRegenerateRecoveryCodes)
			r.Post("/me/2fa/webauthn/register/begin", s.HandleWebAuthnRegisterBegin)
			r.Post("/me/2fa/webauthn/register/finish", s.HandleWebAuthnRegisterFinish)
			r.Post("/me/2fa/webauthn/{id}/delete", s.HandleWebAuthnDelete)
			r.Patch("/settings", s.HandlePatchSettings) // theme; other keys admin-gated in handler

			// Mutations require admin.
			r.Group(func(r chi.Router) {
				r.Use(s.RequireAdmin)
				r.Post("/checks", s.HandleCreateCheck)
				r.Put("/checks/{id}", s.HandleUpdateCheck)
				r.Delete("/checks/{id}", s.HandleDeleteCheck)
				r.Put("/checks/{id}/assignments", s.HandlePutCheckAssignments)
				r.Post("/checks/{id}/mute", s.HandleMuteCheck)
				r.Delete("/checks/{id}/mute", s.HandleUnmuteCheck)

				r.Post("/agents", s.HandleCreateAgent)
				r.Patch("/agents/{id}", s.HandleUpdateAgent)
				r.Put("/agents/{id}/assignments", s.HandlePutAgentAssignments)
				r.Post("/agents/{id}/rotate-token", s.HandleRotateAgentToken)
				r.Put("/agents/{id}/status-page", s.HandlePutAgentStatusPage)
				r.Get("/agents/{id}/health-settings", s.HandleGetAgentHealthSettings)
				r.Put("/agents/{id}/health-settings", s.HandlePutAgentHealthSettings)
				r.Delete("/agents/{id}", s.HandleDeleteAgent)

				r.Post("/assignments", s.HandleBulkAssignments)

				r.Put("/incidents/{id}/description", s.HandlePutIncidentDescription)
				r.Post("/incidents/{id}/updates", s.HandlePostIncidentUpdate)
				r.Put("/incidents/{id}/updates/{updateID}", s.HandlePutIncidentUpdate)
				r.Delete("/incidents/{id}/updates/{updateID}", s.HandleDeleteIncidentUpdate)

				r.Post("/alerts/channels", s.HandleCreateAlertChannel)
				r.Put("/alerts/channels/{id}", s.HandleUpdateAlertChannel)
				r.Delete("/alerts/channels/{id}", s.HandleDeleteAlertChannel)
				r.Post("/alerts/channels/{id}/test", s.HandleTestAlertChannel)

				r.Post("/alerts/rules", s.HandleCreateAlertRule)
				r.Put("/alerts/rules/{id}", s.HandleUpdateAlertRule)
				r.Delete("/alerts/rules/{id}", s.HandleDeleteAlertRule)

				r.Post("/maintenance-windows", s.HandleCreateMaintenanceWindow)
				r.Put("/maintenance-windows/{id}", s.HandleUpdateMaintenanceWindow)
				r.Delete("/maintenance-windows/{id}", s.HandleDeleteMaintenanceWindow)

				r.Put("/status-page", s.HandlePutStatusPage)
				r.Post("/status-pages", s.HandleCreateStatusPage)
				r.Put("/status-pages/{id}", s.HandleUpdateStatusPage)
				r.Delete("/status-pages/{id}", s.HandleDeleteStatusPage)

				r.Get("/users", s.HandleListUsers)
				r.Post("/users", s.HandleCreateUser)
				r.Patch("/users/{id}", s.HandleUpdateUser)
				r.Delete("/users/{id}", s.HandleDeleteUser)

				r.Post("/teams", s.HandleCreateTeam)
				r.Patch("/teams/{id}", s.HandleUpdateTeam)
				r.Put("/teams/{id}/members", s.HandlePutTeamMembers)
				r.Delete("/teams/{id}", s.HandleDeleteTeam)

				r.Get("/settings/sso", s.HandleGetSSOConfig)
				r.Put("/settings/sso", s.HandlePutSSOConfig)

				r.Post("/media", s.HandleUploadMedia)
			})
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

	// Uploaded brand assets (public; required for favicons/logos on public + agent pages).
	if s.Media != nil {
		r.Handle("/media/*", s.Media.Handler())
	}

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
				r.Method, uri, clientIP(r), ww.Status(), ww.BytesWritten(), time.Since(start))
		}()
		next.ServeHTTP(ww, r)
	})
}

// Cache-Control values for public HTTP responses.
const (
	// publicStatusCacheControl is a short TTL for GET /api/public/status(+/{slug}).
	publicStatusCacheControl = "public, max-age=10"
	// hashedAssetCacheControl is for Vite content-hashed /assets/* (filenames change on rebuild).
	hashedAssetCacheControl = "public, max-age=31536000, immutable"
)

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
			if strings.HasPrefix(path, "assets/") {
				w.Header().Set("Cache-Control", hashedAssetCacheControl)
			} else {
				// HTML shell / non-hashed files must revalidate so deploys take effect.
				w.Header().Set("Cache-Control", "no-cache")
			}
			fileServer.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFileFS(w, r, webFS, "index.html")
	})
}
