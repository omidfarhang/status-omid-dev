package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/agentws"
	"github.com/omidfarhang/status-omid-dev/internal/alerts"
	"github.com/omidfarhang/status-omid-dev/internal/api"
	"github.com/omidfarhang/status-omid-dev/internal/auth"
	"github.com/omidfarhang/status-omid-dev/internal/config"
	"github.com/omidfarhang/status-omid-dev/internal/db"
	"github.com/omidfarhang/status-omid-dev/internal/localagent"
	"github.com/omidfarhang/status-omid-dev/internal/scheduler"
	"github.com/omidfarhang/status-omid-dev/internal/store"
	"github.com/omidfarhang/status-omid-dev/internal/ui"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	sqlDB, err := db.Open(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer sqlDB.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := auth.EnsureLocalAgent(ctx, sqlDB); err != nil {
		log.Fatalf("seed local agent: %v", err)
	}

	webFS, err := ui.FS()
	if err != nil {
		log.Fatalf("embed ui: %v", err)
	}

	authStore := &auth.Store{DB: sqlDB, SessionTTL: cfg.SessionTTL}

	dataStore := &store.Store{DB: sqlDB}
	dispatcher := &alerts.Dispatcher{Store: dataStore}
	eng := &scheduler.Engine{Store: dataStore, Alerts: dispatcher}
	hub := agentws.New(dataStore, eng)
	local := localagent.New(dataStore, eng)
	go local.Start(ctx)
	go scheduler.StartOfflineSweeper(ctx, dataStore, eng)
	go scheduler.StartRetentionPruner(ctx, dataStore, cfg.RetentionDays)
	go auth.StartSessionCleanup(ctx, authStore)

	srv := &api.Server{
		Cfg:       cfg,
		DB:        sqlDB,
		Auth:      authStore,
		Store:     dataStore,
		Scheduler: eng,
		AgentHub:  hub,
		WebFS:     webFS,
	}

	httpSrv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           srv.NewRouter(),
		ReadHeaderTimeout: 10 * time.Second,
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
