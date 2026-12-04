package main

import (
	"context"
	"log"

	"github.com/omidfarhang/status-omid-dev/internal/auth"
	"github.com/omidfarhang/status-omid-dev/internal/config"
	"github.com/omidfarhang/status-omid-dev/internal/db"
	"github.com/omidfarhang/status-omid-dev/internal/seed"
	"github.com/omidfarhang/status-omid-dev/internal/store"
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

	ctx := context.Background()
	if err := auth.EnsureLocalAgent(ctx, sqlDB); err != nil {
		log.Fatalf("seed local agent: %v", err)
	}

	st := &store.Store{DB: sqlDB}
	res, err := seed.SeedDemo(ctx, st)
	if err != nil {
		log.Fatalf("demo seed: %v", err)
	}
	if res.Skipped {
		log.Printf("demo data already present (settings.demo_seeded=%s); nothing to do", seed.SettingsVersion())
		return
	}
	if res.Repaired {
		log.Printf("demo seed upgraded: status_page=%v maintenance=%d channels=%d rules=%d alert_events=%d",
			res.StatusPage, res.Maintenance, res.Channels, res.Rules, res.AlertEvents)
		return
	}
	log.Printf("demo seed complete: checks=%d results=%d incidents=%d (open=%d) status_page=%v maintenance=%d channels=%d rules=%d alert_events=%d",
		res.Checks, res.Results, res.Incidents, res.OpenIncident, res.StatusPage, res.Maintenance,
		res.Channels, res.Rules, res.AlertEvents)
}
