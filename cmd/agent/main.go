package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/omidfarhang/status-omid-dev/agent/client"
	"github.com/omidfarhang/status-omid-dev/agent/runner"
	"github.com/omidfarhang/status-omid-dev/agent/store"
)

// Version is reported on hello/heartbeat (override via -ldflags).
var Version = "0.1.0"

func main() {
	baseURL := strings.TrimSpace(os.Getenv("STATUS_URL"))
	token := strings.TrimSpace(os.Getenv("STATUS_TOKEN"))
	dataDir := strings.TrimSpace(os.Getenv("DATA_DIR"))
	if dataDir == "" {
		dataDir = "./agent-data"
	}

	if baseURL == "" || token == "" {
		log.Fatal("STATUS_URL and STATUS_TOKEN are required")
	}

	st, err := store.Open(dataDir)
	if err != nil {
		log.Fatalf("agent store: %v", err)
	}
	defer st.Close()

	cl, err := client.New(baseURL, token, Version, st)
	if err != nil {
		log.Fatalf("agent client: %v", err)
	}

	rn := runner.New(st)
	rn.AfterResult = cl.NotifyPending
	cl.OnConfig = rn.Wake

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go rn.Start(ctx)
	go cl.Start(ctx)

	log.Printf("status-agent %s starting (url=%s data=%s)", Version, baseURL, dataDir)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	log.Printf("status-agent shutting down")
	cancel()
	// Brief grace for in-flight HTTP/WS writes.
	time.Sleep(200 * time.Millisecond)
}
