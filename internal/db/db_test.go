package db_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/omidfarhang/status-omid-dev/internal/db"
)

func TestOpenSQLiteMigrations(t *testing.T) {
	path := filepath.Join(t.TempDir(), "status.db")
	d, err := db.Open("sqlite://" + path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer d.Close()

	if d.Dialect != db.SQLite {
		t.Fatalf("dialect = %v, want SQLite", d.Dialect)
	}

	var mode string
	if err := d.SQL.QueryRow(`PRAGMA journal_mode`).Scan(&mode); err != nil {
		t.Fatalf("journal_mode: %v", err)
	}
	if mode != "wal" {
		t.Fatalf("journal_mode = %q, want wal", mode)
	}

	var n int
	if err := d.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM schema_migrations`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n < 3 {
		t.Fatalf("expected >= 3 migrations, got %d", n)
	}

	var idx int
	if err := d.QueryRowContext(context.Background(), `
		SELECT COUNT(*) FROM sqlite_master
		WHERE type = 'index' AND name = 'results_checked_at_idx'
	`).Scan(&idx); err != nil {
		t.Fatal(err)
	}
	if idx != 1 {
		t.Fatalf("results_checked_at_idx missing")
	}

	id, err := d.ExecInsertID(context.Background(), `
		INSERT INTO agents (name, labels_json, online) VALUES (?, '{}', 0)
	`, "test-agent")
	if err != nil {
		t.Fatal(err)
	}
	if id <= 0 {
		t.Fatalf("id = %d", id)
	}
}

func TestRewritePostgresPlaceholders(t *testing.T) {
	got := (&db.DB{Dialect: db.Postgres}).Rewrite(
		`INSERT OR IGNORE INTO results (id, check_id) VALUES (?, ?)`,
	)
	want := `INSERT INTO results (id, check_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`
	if got != want {
		t.Fatalf("rewrite =\n%q\nwant\n%q", got, want)
	}
}

func TestOpenRejectsEmpty(t *testing.T) {
	if _, err := db.Open(""); err == nil {
		t.Fatal("expected error")
	}
}

func TestOpenPostgresIfConfigured(t *testing.T) {
	dsn := os.Getenv("STATUS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set STATUS_TEST_DATABASE_URL to run Postgres integration test")
	}
	d, err := db.Open(dsn)
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	defer d.Close()
	if d.Dialect != db.Postgres {
		t.Fatalf("dialect = %v, want Postgres", d.Dialect)
	}
	id, err := d.ExecInsertID(context.Background(), `
		INSERT INTO agents (name, labels_json, online) VALUES (?, '{}', 0)
	`, "pg-test-agent")
	if err != nil {
		t.Fatal(err)
	}
	if id <= 0 {
		t.Fatalf("id = %d", id)
	}
	_, _ = d.ExecContext(context.Background(), `DELETE FROM agents WHERE id = ?`, id)
}
