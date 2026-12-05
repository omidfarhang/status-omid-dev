package store_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/omidfarhang/status-omid-dev/internal/db"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

func TestInsertAlertEventNullRuleID(t *testing.T) {
	sqlDB, err := db.Open("sqlite://" + filepath.Join(t.TempDir(), "null-rule.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	st := &store.Store{DB: sqlDB}
	ctx := context.Background()
	ch, err := st.CreateAlertChannel(ctx, store.CreateAlertChannelInput{
		Type:   models.AlertChannelWebhook,
		Name:   "h",
		Config: json.RawMessage(`{"url":"http://127.0.0.1/x"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.InsertAlertEvent(ctx, "test:7:123", nil, &ch.ID, "sent", ""); err != nil {
		t.Fatal(err)
	}
	var ruleValid bool
	var ruleID any
	err = sqlDB.QueryRow(`SELECT rule_id IS NOT NULL, rule_id FROM alert_events WHERE dedupe_key = ?`, "test:7:123").Scan(&ruleValid, &ruleID)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("ruleValid=%v ruleID=%#v", ruleValid, ruleID)
	list, _, err := st.ListAlertEvents(ctx, store.ListAlertEventsFilter{Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("len=%d", len(list))
	}
	if list[0].RuleID != nil {
		t.Fatalf("RuleID=%v", *list[0].RuleID)
	}
	if list[0].ChannelID == nil || *list[0].ChannelID != ch.ID {
		t.Fatalf("ChannelID=%v", list[0].ChannelID)
	}
}
