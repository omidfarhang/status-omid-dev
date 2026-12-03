package store_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/omidfarhang/status-omid-dev/internal/auth"
	"github.com/omidfarhang/status-omid-dev/internal/db"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

func TestCreateAgentControlDirection(t *testing.T) {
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

	if _, err := st.CreateAgent(ctx, store.CreateAgentInput{Name: "needs-addr"}); err == nil {
		t.Fatal("expected control_address required for default main_to_agent")
	}

	addr := "10.0.0.8:8091"
	a, err := st.CreateAgent(ctx, store.CreateAgentInput{
		Name:           "inbound",
		ControlAddress: &addr,
	})
	if err != nil {
		t.Fatal(err)
	}
	if a.ControlDirection != models.ControlDirectionMainToAgent {
		t.Fatalf("direction %q", a.ControlDirection)
	}
	if a.ControlAddress == nil || *a.ControlAddress != addr {
		t.Fatalf("control address %#v", a.ControlAddress)
	}
	if a.Token == "" {
		t.Fatal("expected token")
	}
	secret, err := st.GetAgentTokenSecret(ctx, a.ID)
	if err != nil || secret != a.Token {
		t.Fatalf("token_secret=%q err=%v", secret, err)
	}

	list, err := st.ListMainToAgentAgents(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != a.ID {
		t.Fatalf("list %#v", list)
	}

	out, err := st.CreateAgent(ctx, store.CreateAgentInput{
		Name:             "outbound",
		ControlDirection: models.ControlDirectionAgentToMain,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.ControlDirection != models.ControlDirectionAgentToMain {
		t.Fatalf("direction %q", out.ControlDirection)
	}

	_, err = st.UpdateAgent(ctx, out.ID, store.UpdateAgentInput{
		Name:             out.Name,
		LabelsJSON:       "{}",
		ControlDirection: models.ControlDirectionMainToAgent,
	})
	if err == nil {
		t.Fatal("expected control_address required when switching to main_to_agent")
	}
}
