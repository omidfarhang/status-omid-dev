package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/agentdial"
	"github.com/omidfarhang/status-omid-dev/internal/agenthealth"
	"github.com/omidfarhang/status-omid-dev/internal/agentws"
	"github.com/omidfarhang/status-omid-dev/internal/alerts"
	"github.com/omidfarhang/status-omid-dev/internal/api"
	"github.com/omidfarhang/status-omid-dev/internal/auth"
	"github.com/omidfarhang/status-omid-dev/internal/config"
	"github.com/omidfarhang/status-omid-dev/internal/db"
	"github.com/omidfarhang/status-omid-dev/internal/ha"
	"github.com/omidfarhang/status-omid-dev/internal/localagent"
	"github.com/omidfarhang/status-omid-dev/internal/media"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/scheduler"
	"github.com/omidfarhang/status-omid-dev/internal/store"
	"github.com/omidfarhang/status-omid-dev/internal/ui"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	health, err := agenthealth.FromEnv(os.Getenv)
	if err != nil {
		log.Fatal(err)
	}

	sqlDB, err := db.Open(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer sqlDB.Close()

	haOpts := ha.Options{Enabled: cfg.HAEnabled, InstanceID: cfg.InstanceID}
	if err := ha.ValidateForDB(haOpts, sqlDB.Dialect); err != nil {
		log.Fatalf("ha: %v", err)
	}
	tracker := ha.NewTracker(haOpts, sqlDB.Dialect)
	log.Printf("status instance=%s ha=%v dialect=%s", tracker.InstanceID(), cfg.HAEnabled, sqlDB.Dialect)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := auth.EnsureLocalAgent(ctx, sqlDB); err != nil {
		log.Fatalf("seed local agent: %v", err)
	}

	webFS, err := ui.FS()
	if err != nil {
		log.Fatalf("embed ui: %v", err)
	}

	secrets := cfg.SecretsBox()
	if secrets.Enabled() {
		log.Printf("secrets encryption: enabled (TOTP, agent token_secret, SSO, alert channels)")
	} else {
		log.Printf("secrets encryption: disabled (set SECRETS_ENCRYPTION_KEY to envelope-encrypt TOTP, agent token_secret, SSO, and alert channel secrets at rest)")
	}

	authStore := &auth.Store{DB: sqlDB, SessionTTL: cfg.SessionTTL, Secrets: secrets}
	dataStore := &store.Store{DB: sqlDB, PublicURL: cfg.PublicURL, Secrets: secrets}

	if n, err := authStore.ReencryptTOTPSecrets(ctx); err != nil {
		log.Fatalf("reencrypt totp secrets: %v", err)
	} else if n > 0 {
		log.Printf("reencrypted %d plaintext TOTP secret(s)", n)
	}
	if n, err := dataStore.ReencryptAgentTokenSecrets(ctx); err != nil {
		log.Fatalf("reencrypt agent token secrets: %v", err)
	} else if n > 0 {
		log.Printf("reencrypted %d plaintext agent token_secret(s)", n)
	}
	if n, err := authStore.ReencryptSSOSecrets(ctx); err != nil {
		log.Fatalf("reencrypt sso secrets: %v", err)
	} else if n > 0 {
		log.Printf("reencrypted SSO config secrets at rest")
	}
	if n, err := dataStore.ReencryptAlertChannelSecrets(ctx); err != nil {
		log.Fatalf("reencrypt alert channel secrets: %v", err)
	} else if n > 0 {
		log.Printf("reencrypted %d alert channel config(s)", n)
	}

	dispatcher := &alerts.Dispatcher{Store: dataStore}
	eng := &scheduler.Engine{Store: dataStore, Alerts: dispatcher}
	hub := agentws.New(dataStore, eng)

	bus := ha.NewConfigBus(sqlDB, cfg.DatabaseURL, tracker.InstanceID(), cfg.HAEnabled)
	eng.Broadcaster = bus
	// Peer NOTIFY → local hub push + leader local-agent wake (no re-broadcast).
	bus.OnConfigChange(eng.NotifyChangeFromPeer)
	go bus.Listen(ctx)

	// Construct once so OnChange is registered a single time; Start only while leading.
	local := localagent.New(dataStore, eng)
	dialer := agentdial.New(dataStore, eng)

	// Singleton workers (local checker, dialer, sweepers) run only on the leader.
	// All replicas serve HTTP + agent WebSocket/HTTP (agent→main inbound).
	go ha.RunLeader(ctx, sqlDB, haOpts, tracker, func(leadCtx context.Context) {
		go local.Start(leadCtx)
		go runLocalHealth(leadCtx, dataStore, health)
		go dialer.Start(leadCtx)
		go scheduler.StartOfflineSweeper(leadCtx, dataStore, eng)
		go scheduler.StartAgentHealth(leadCtx, dispatcher, cfg.AgentHealthChannelIDs)
		go scheduler.StartRetentionPruner(leadCtx, dataStore, cfg.RetentionDays)
		go auth.StartSessionCleanup(leadCtx, authStore)
		<-leadCtx.Done()
	})

	mediaStore, err := media.New(cfg.DataDir)
	if err != nil {
		log.Fatalf("media store: %v", err)
	}

	srv := &api.Server{
		Cfg:       cfg,
		DB:        sqlDB,
		Auth:      authStore,
		Store:     dataStore,
		Media:     mediaStore,
		Scheduler: eng,
		AgentHub:  hub,
		HA:        tracker,
		WebFS:     webFS,
	}

	httpSrv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           srv.NewRouter(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second, // headers + body (JSON 1 MiB / media ~2 MiB)
		WriteTimeout:      60 * time.Second, // cleared on WebSocket Hijack
		IdleTimeout:       90 * time.Second,
	}

	go func() {
		log.Printf("status server listening on %s", cfg.ListenAddr)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	cancel()
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}

func runLocalHealth(ctx context.Context, dataStore *store.Store, fallback *agenthealth.Sampler) {
	id, err := dataStore.LocalAgentID(ctx)
	if err != nil {
		log.Printf("local agent health: %v", err)
		return
	}
	controller := agenthealth.Controller{
		Context: ctx, Fallback: fallback, DefaultHTTPSURL: "https://www.google.com/",
		Publish: func(sampleCtx context.Context, sample *models.AgentHealthSample) {
			if err := dataStore.ApplyAgentReport(sampleCtx, id, "builtin", nil, nil, sample); err != nil && sampleCtx.Err() == nil {
				log.Printf("local agent health: %v", err)
			}
		},
	}
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		settings, err := dataStore.GetAgentHealthSettings(ctx, id)
		if err == nil {
			var config *models.AgentHealthConfig
			if settings != nil {
				config = &settings.AgentHealthConfig
			}
			err = controller.Apply(config)
		}
		if err != nil && ctx.Err() == nil {
			log.Printf("local agent health settings: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
