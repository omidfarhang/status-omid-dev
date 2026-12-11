package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
	mainstore "github.com/omidfarhang/status-omid-dev/internal/store"

	_ "github.com/ncruces/go-sqlite3/driver"
)

const (
	metaConfigVersion = "config_version"
	metaStatusPage    = "status_page"
	metaHealthConfig  = "health_config"
	// DefaultRetention is how long acked results are kept locally.
	DefaultRetention = 24 * time.Hour
	// MinRetention is the architecture floor (≥24h for multi-hour main outages).
	MinRetention = 24 * time.Hour
)

// ParseRetention parses a duration string (e.g. "24h", "72h", "48h30m").
// Empty / invalid values fall back to DefaultRetention. Values below MinRetention are raised.
func ParseRetention(raw string) time.Duration {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return DefaultRetention
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return DefaultRetention
	}
	if d < MinRetention {
		return MinRetention
	}
	return d
}

// Result is a locally buffered probe outcome awaiting (or already having) main ack.
type Result struct {
	ID        string
	CheckID   int64
	OK        bool
	LatencyMs int
	Message   string
	CheckedAt time.Time
	Acked     bool
	CreatedAt time.Time
}

// Store is the agent-local SQLite cache (assigned config + durable results).
type Store struct {
	DB *sql.DB
}

// Open creates DATA_DIR if needed and opens agent.db with the schema applied.
func Open(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	path := filepath.Join(dataDir, "agent.db")
	dsn := "file:" + filepath.ToSlash(path) + "?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)"
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}
	st := &Store{DB: db}
	if err := st.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return st, nil
}

// Close closes the underlying database.
func (s *Store) Close() error {
	if s == nil || s.DB == nil {
		return nil
	}
	return s.DB.Close()
}

func (s *Store) migrate() error {
	_, err := s.DB.Exec(`
		CREATE TABLE IF NOT EXISTS config_meta (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		);
		CREATE TABLE IF NOT EXISTS assigned_checks (
			id INTEGER PRIMARY KEY,
			payload TEXT NOT NULL
		);
		CREATE TABLE IF NOT EXISTS results (
			id TEXT PRIMARY KEY,
			check_id INTEGER NOT NULL,
			ok INTEGER NOT NULL,
			latency_ms INTEGER,
			message TEXT NOT NULL DEFAULT '',
			checked_at TEXT NOT NULL,
			acked INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
		);
		CREATE INDEX IF NOT EXISTS results_pending_checked_idx ON results (acked, checked_at);
	`)
	return err
}

// ConfigVersion returns the last applied config_version (0 if none).
func (s *Store) ConfigVersion(ctx context.Context) (int64, error) {
	var v string
	err := s.DB.QueryRowContext(ctx, `SELECT value FROM config_meta WHERE key = ?`, metaConfigVersion).Scan(&v)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("config_version: %w", err)
	}
	return n, nil
}

// ApplySnapshot replaces assigned checks, stores config_version, and caches status page settings.
func (s *Store) ApplySnapshot(ctx context.Context, version int64, checks []models.Check, statusPage models.AgentStatusPageConfig, healthConfig *models.AgentHealthConfig) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `DELETE FROM assigned_checks`); err != nil {
		return err
	}
	for _, c := range checks {
		payload, err := json.Marshal(c)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO assigned_checks (id, payload) VALUES (?, ?)
		`, c.ID, string(payload)); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO config_meta (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value
	`, metaConfigVersion, strconv.FormatInt(version, 10)); err != nil {
		return err
	}
	spPayload, err := json.Marshal(statusPage)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO config_meta (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value
	`, metaStatusPage, string(spPayload)); err != nil {
		return err
	}
	payload, err := json.Marshal(healthConfig)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO config_meta (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value
	`, metaHealthConfig, string(payload)); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) HealthConfig(ctx context.Context) (*models.AgentHealthConfig, error) {
	var raw string
	err := s.DB.QueryRowContext(ctx, `SELECT value FROM config_meta WHERE key = ?`, metaHealthConfig).Scan(&raw)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var config *models.AgentHealthConfig
	if err := json.Unmarshal([]byte(raw), &config); err != nil {
		return nil, err
	}
	return config, nil
}

// StatusPageConfig returns the cached agent-local status page settings (disabled default).
func (s *Store) StatusPageConfig(ctx context.Context) (models.AgentStatusPageConfig, error) {
	cfg := models.DefaultAgentStatusPageConfig()
	var raw string
	err := s.DB.QueryRowContext(ctx, `SELECT value FROM config_meta WHERE key = ?`, metaStatusPage).Scan(&raw)
	if err == sql.ErrNoRows {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return models.DefaultAgentStatusPageConfig(), nil
	}
	if cfg.CheckIDs == nil {
		cfg.CheckIDs = []int64{}
	}
	if strings.TrimSpace(cfg.ListenAddr) == "" {
		cfg.ListenAddr = "0.0.0.0:8090"
	}
	if strings.TrimSpace(cfg.Title) == "" {
		cfg.Title = "Status"
	}
	_ = mainstore.NormalizeAgentHistorySettings(&cfg)
	return cfg, nil
}

// ListChecks returns the cached assigned check list.
func (s *Store) ListChecks(ctx context.Context) ([]models.Check, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT payload FROM assigned_checks ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.Check
	for rows.Next() {
		var payload string
		if err := rows.Scan(&payload); err != nil {
			return nil, err
		}
		var c models.Check
		if err := json.Unmarshal([]byte(payload), &c); err != nil {
			return nil, fmt.Errorf("decode check: %w", err)
		}
		out = append(out, c)
	}
	if out == nil {
		out = []models.Check{}
	}
	return out, rows.Err()
}

// InsertResult persists a probe outcome as pending (acked=0). Idempotent by id.
func (s *Store) InsertResult(ctx context.Context, r Result) error {
	if r.ID == "" || r.CheckID == 0 {
		return fmt.Errorf("result requires id and check_id")
	}
	checked := r.CheckedAt.UTC()
	if checked.IsZero() {
		checked = time.Now().UTC()
	}
	ok := 0
	if r.OK {
		ok = 1
	}
	var latency any
	if r.LatencyMs > 0 || r.OK {
		latency = r.LatencyMs
	}
	_, err := s.DB.ExecContext(ctx, `
		INSERT OR IGNORE INTO results (id, check_id, ok, latency_ms, message, checked_at, acked)
		VALUES (?, ?, ?, ?, ?, ?, 0)
	`, r.ID, r.CheckID, ok, latency, r.Message, checked.Format(time.RFC3339Nano))
	return err
}

// ListPending returns unacked results in chronological order (oldest first).
func (s *Store) ListPending(ctx context.Context, limit int) ([]Result, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.DB.QueryContext(ctx, `
		SELECT id, check_id, ok, latency_ms, message, checked_at, acked, created_at
		FROM results
		WHERE acked = 0
		ORDER BY checked_at ASC
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Result
	for rows.Next() {
		r, err := scanResult(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	if out == nil {
		out = []Result{}
	}
	return out, rows.Err()
}

// MarkAcked marks the given result IDs as acknowledged by main.
func (s *Store) MarkAcked(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, `UPDATE results SET acked = 1 WHERE id = ?`, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// PruneAcked deletes acked results older than retention (default 24h).
func (s *Store) PruneAcked(ctx context.Context, retention time.Duration) (int64, error) {
	if retention <= 0 {
		retention = DefaultRetention
	}
	cutoff := time.Now().UTC().Add(-retention).Format(time.RFC3339Nano)
	res, err := s.DB.ExecContext(ctx, `
		DELETE FROM results WHERE acked = 1 AND checked_at < ?
	`, cutoff)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// PruneStalePending deletes unacked results older than retention so a forever-offline
// main cannot grow the local DB without bound.
func (s *Store) PruneStalePending(ctx context.Context, retention time.Duration) (int64, error) {
	if retention <= 0 {
		retention = DefaultRetention
	}
	cutoff := time.Now().UTC().Add(-retention).Format(time.RFC3339Nano)
	res, err := s.DB.ExecContext(ctx, `
		DELETE FROM results WHERE acked = 0 AND checked_at < ?
	`, cutoff)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func scanResult(row interface {
	Scan(dest ...any) error
}) (Result, error) {
	var r Result
	var okInt, ackedInt int
	var latency sql.NullInt64
	var checked, created string
	if err := row.Scan(&r.ID, &r.CheckID, &okInt, &latency, &r.Message, &checked, &ackedInt, &created); err != nil {
		return r, err
	}
	r.OK = okInt == 1
	r.Acked = ackedInt == 1
	if latency.Valid {
		r.LatencyMs = int(latency.Int64)
	}
	ct, err := time.Parse(time.RFC3339Nano, checked)
	if err != nil {
		ct, err = time.Parse(time.RFC3339, checked)
		if err != nil {
			return r, err
		}
	}
	r.CheckedAt = ct
	crt, err := time.Parse(time.RFC3339Nano, created)
	if err != nil {
		crt, err = time.Parse(time.RFC3339, created)
		if err != nil {
			return r, err
		}
	}
	r.CreatedAt = crt
	return r, nil
}
