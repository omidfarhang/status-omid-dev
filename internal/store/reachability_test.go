package store_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/omidfarhang/status-omid-dev/internal/auth"
	"github.com/omidfarhang/status-omid-dev/internal/db"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

func TestAgentReachabilityEnrichmentAndProbeAddressBump(t *testing.T) {
	sqlDB, err := db.Open("sqlite://" + filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	ctx := context.Background()
	if err := auth.EnsureLocalAgent(ctx, sqlDB); err != nil {
		t.Fatal(err)
	}
	st := &store.Store{DB: sqlDB}

	localID, err := st.LocalAgentID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	probe := "192.0.2.10:8080"
	target, err := st.CreateAgent(ctx, store.CreateAgentInput{
		Name:             "edge-b",
		LabelsJSON:       "{}",
		ProbeAddress:     &probe,
		ControlDirection: models.ControlDirectionAgentToMain,
	})
	if err != nil {
		t.Fatal(err)
	}

	cfg, _ := json.Marshal(map[string]any{
		"target_agent_id": target.ID,
		"method":          "tcp",
		"port":            8080,
	})
	check, err := st.CreateCheck(ctx, store.CreateCheckInput{
		Name:          "A sees B",
		Type:          models.CheckTypeAgentReachability,
		Config:        cfg,
		IntervalSec:   60,
		TimeoutMs:     1000,
		FailThreshold: 2,
		AgentIDs:      []int64{localID},
	})
	if err != nil {
		t.Fatal(err)
	}

	snap, err := st.AgentConfigSnapshot(ctx, localID)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Checks) != 1 {
		t.Fatalf("checks = %d", len(snap.Checks))
	}
	var enriched map[string]any
	if err := json.Unmarshal([]byte(snap.Checks[0].ConfigJSON), &enriched); err != nil {
		t.Fatal(err)
	}
	if enriched["resolved_host"] != "192.0.2.10" {
		t.Fatalf("resolved_host = %#v", enriched["resolved_host"])
	}

	before := snap.ConfigVersion
	newProbe := "192.0.2.11:9090"
	if _, err := st.UpdateAgent(ctx, target.ID, store.UpdateAgentInput{
		Name:             target.Name,
		LabelsJSON:       "{}",
		ProbeAddress:     &newProbe,
		ControlDirection: models.ControlDirectionAgentToMain,
	}); err != nil {
		t.Fatal(err)
	}
	local, err := st.GetAgent(ctx, localID)
	if err != nil {
		t.Fatal(err)
	}
	if local.ConfigVersion <= before {
		t.Fatalf("expected config_version bump after probe_address change; before=%d after=%d", before, local.ConfigVersion)
	}

	// Missing probe_address on target should reject create.
	bare, err := st.CreateAgent(ctx, store.CreateAgentInput{Name: "no-probe", LabelsJSON: "{}", ControlDirection: models.ControlDirectionAgentToMain})
	if err != nil {
		t.Fatal(err)
	}
	badCfg, _ := json.Marshal(map[string]any{"target_agent_id": bare.ID, "method": "icmp"})
	_, err = st.CreateCheck(ctx, store.CreateCheckInput{
		Name:          "bad",
		Type:          models.CheckTypeAgentReachability,
		Config:        badCfg,
		IntervalSec:   60,
		TimeoutMs:     1000,
		FailThreshold: 1,
		AgentIDs:      []int64{localID},
	})
	if err == nil {
		t.Fatal("expected error when target lacks probe_address")
	}

	_ = check
}

func TestCreateICMPDNSSSLChecks(t *testing.T) {
	sqlDB, err := db.Open("sqlite://" + filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	ctx := context.Background()
	if err := auth.EnsureLocalAgent(ctx, sqlDB); err != nil {
		t.Fatal(err)
	}
	st := &store.Store{DB: sqlDB}
	localID, err := st.LocalAgentID(ctx)
	if err != nil {
		t.Fatal(err)
	}

	cases := []store.CreateCheckInput{
		{
			Name: "ping", Type: models.CheckTypeICMP, Config: []byte(`{"host":"127.0.0.1","count":1}`),
			IntervalSec: 60, TimeoutMs: 1000, FailThreshold: 2, AgentIDs: []int64{localID},
		},
		{
			Name: "dns", Type: models.CheckTypeDNS, Config: []byte(`{"name":"localhost","record_type":"A"}`),
			IntervalSec: 60, TimeoutMs: 1000, FailThreshold: 2, AgentIDs: []int64{localID},
		},
		{
			Name: "ssl", Type: models.CheckTypeSSL, Config: []byte(`{"host":"example.com","port":443,"warn_days":30,"crit_days":7}`),
			IntervalSec: 60, TimeoutMs: 1000, FailThreshold: 2, AgentIDs: []int64{localID},
		},
		{
			Name: "chain", Type: models.CheckTypeHTTPChain,
			Config: []byte(`{"steps":[{"name":"root","url":"https://example.com/","expected_status":200}]}`),
			IntervalSec: 60, TimeoutMs: 5000, FailThreshold: 2, AgentIDs: []int64{localID},
		},
	}
	for _, in := range cases {
		c, err := st.CreateCheck(ctx, in)
		if err != nil {
			t.Fatalf("%s: %v", in.Type, err)
		}
		if c.Type != in.Type {
			t.Fatalf("type = %s", c.Type)
		}
	}
}
