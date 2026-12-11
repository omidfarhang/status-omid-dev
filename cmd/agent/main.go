package main

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/omidfarhang/status-omid-dev/agent/client"
	"github.com/omidfarhang/status-omid-dev/agent/controlserver"
	"github.com/omidfarhang/status-omid-dev/agent/runner"
	"github.com/omidfarhang/status-omid-dev/agent/statuspage"
	"github.com/omidfarhang/status-omid-dev/agent/store"
	"github.com/omidfarhang/status-omid-dev/internal/agenthealth"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/version"
)

// parseLabelsEnv parses STATUS_LABELS JSON object into string map.
func parseLabelsEnv(raw string) map[string]string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var m map[string]string
	if err := json.Unmarshal([]byte(raw), &m); err != nil || len(m) == 0 {
		return nil
	}
	return m
}

func main() {
	baseURL := strings.TrimSpace(os.Getenv("STATUS_URL"))
	controlListen := strings.TrimSpace(os.Getenv("STATUS_CONTROL_LISTEN"))
	token := strings.TrimSpace(os.Getenv("STATUS_TOKEN"))
	dataDir := strings.TrimSpace(os.Getenv("DATA_DIR"))
	if dataDir == "" {
		dataDir = "./agent-data"
	}
	retention := store.ParseRetention(os.Getenv("STATUS_RETENTION"))
	labels := parseLabelsEnv(os.Getenv("STATUS_LABELS"))
	legacyHealth, err := agenthealth.FromEnv(os.Getenv)
	if err != nil {
		log.Fatal(err)
	}

	if token == "" {
		log.Fatal("STATUS_TOKEN is required")
	}
	if controlListen == "" && baseURL == "" {
		log.Fatal("set STATUS_CONTROL_LISTEN (main→agent) or STATUS_URL (agent→main)")
	}
	if controlListen != "" && baseURL != "" {
		log.Fatal("set only one of STATUS_CONTROL_LISTEN or STATUS_URL")
	}

	st, err := store.Open(dataDir)
	if err != nil {
		log.Fatalf("agent store: %v", err)
	}
	defer st.Close()

	sp := statuspage.New(st, baseURL)
	defer sp.Stop()

	// Apply cached status page settings before connecting (offline-friendly).
	if cfg, err := st.StatusPageConfig(context.Background()); err == nil {
		if err := sp.Apply(cfg); err != nil {
			log.Printf("agent status page: %v", err)
		}
	}

	rn := runner.New(st)
	onStatusPage := func(cfg models.AgentStatusPageConfig) {
		if err := sp.Apply(cfg); err != nil {
			log.Printf("agent status page: %v", err)
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	health := &agenthealth.Controller{Context: ctx, Fallback: legacyHealth, DefaultHTTPSURL: baseURL}
	onHealthConfig := func(config *models.AgentHealthConfig) {
		if err := health.Apply(config); err != nil {
			log.Printf("agent health: %v", err)
		}
	}
	cachedHealth, err := st.HealthConfig(ctx)
	if err != nil {
		log.Printf("agent health cache: %v", err)
	}
	onHealthConfig(cachedHealth)
	go rn.Start(ctx)

	if controlListen != "" {
		srv, err := controlserver.New(controlListen, token, version.Version, st)
		if err != nil {
			log.Fatalf("agent control: %v", err)
		}
		srv.Retention = retention
		srv.Health = health.Latest
		srv.OnHealthConfig = onHealthConfig
		if len(labels) > 0 {
			srv.Labels = labels
		}
		rn.AfterResult = srv.NotifyPending
		srv.OnConfig = rn.Wake
		srv.OnStatusPage = onStatusPage
		go srv.Start(ctx)
		log.Printf("status-agent %s starting (main→agent listen=%s data=%s retention=%s)", version.Version, controlListen, dataDir, retention)
	} else {
		cl, err := client.New(baseURL, token, version.Version, st)
		if err != nil {
			log.Fatalf("agent client: %v", err)
		}
		cl.Retention = retention
		cl.Health = health.Latest
		cl.OnHealthConfig = onHealthConfig
		if len(labels) > 0 {
			cl.Labels = labels
		}
		rn.AfterResult = cl.NotifyPending
		cl.OnConfig = rn.Wake
		cl.OnStatusPage = onStatusPage
		go cl.Start(ctx)
		log.Printf("status-agent %s starting (agent→main url=%s data=%s retention=%s)", version.Version, baseURL, dataDir, retention)
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	log.Printf("status-agent shutting down")
	cancel()
	sp.Stop()
	// Brief grace for in-flight HTTP/WS writes.
	time.Sleep(200 * time.Millisecond)
}
