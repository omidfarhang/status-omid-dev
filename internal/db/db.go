package db

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	_ "github.com/jackc/pgx/v5/stdlib"
	// CGO-free SQLite via WASM. Prefer this over modernc.org/sqlite when that
	// module is unavailable; both avoid CGO for container builds.
	_ "github.com/ncruces/go-sqlite3/driver"
)

//go:embed migrations/sqlite/*.sql migrations/postgres/*.sql
var migrationsFS embed.FS

// Dialect identifies the SQL dialect / driver in use.
type Dialect int

const (
	SQLite Dialect = iota
	Postgres
)

func (d Dialect) String() string {
	switch d {
	case Postgres:
		return "postgres"
	default:
		return "sqlite"
	}
}

// DB wraps database/sql with dialect-aware query rewriting (? placeholders,
// INSERT OR IGNORE) so callers can keep a single SQL style.
type DB struct {
	SQL     *sql.DB
	Dialect Dialect
}

// Tx is a dialect-aware transaction.
type Tx struct {
	SQL     *sql.Tx
	Dialect Dialect
}

// Open opens the database from a DATABASE_URL-style string and runs migrations.
// Supported:
//   - sqlite:///path/to/file.db or sqlite://relative/path.db (plain paths also accepted)
//   - postgres://... or postgresql://... (libpq / pgx DSN)
func Open(databaseURL string) (*DB, error) {
	dialect, dsn, err := parseURL(databaseURL)
	if err != nil {
		return nil, err
	}

	var sqlDB *sql.DB
	switch dialect {
	case SQLite:
		if err := os.MkdirAll(filepath.Dir(dsn), 0o755); err != nil {
			return nil, fmt.Errorf("create data dir: %w", err)
		}
		// WAL improves concurrent readers under the single-writer MaxOpenConns(1) pool.
		fileDSN := "file:" + filepath.ToSlash(dsn) +
			"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)"
		sqlDB, err = sql.Open("sqlite3", fileDSN)
		if err != nil {
			return nil, fmt.Errorf("open sqlite: %w", err)
		}
		sqlDB.SetMaxOpenConns(1)
	case Postgres:
		sqlDB, err = sql.Open("pgx", dsn)
		if err != nil {
			return nil, fmt.Errorf("open postgres: %w", err)
		}
		sqlDB.SetMaxOpenConns(10)
		sqlDB.SetMaxIdleConns(5)
	default:
		return nil, fmt.Errorf("unsupported dialect")
	}

	if err := sqlDB.Ping(); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("ping %s: %w", dialect, err)
	}

	db := &DB{SQL: sqlDB, Dialect: dialect}
	if err := db.runMigrations(); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	return db, nil
}

// Close closes the underlying database.
func (d *DB) Close() error {
	if d == nil || d.SQL == nil {
		return nil
	}
	return d.SQL.Close()
}

// Rewrite adapts a SQLite-style query for the active dialect.
func (d *DB) Rewrite(query string) string {
	return rewrite(d.Dialect, query)
}

func (t *Tx) Rewrite(query string) string {
	return rewrite(t.Dialect, query)
}

var insertOrIgnoreRE = regexp.MustCompile(`(?i)INSERT\s+OR\s+IGNORE\s+INTO`)

func rewrite(dialect Dialect, query string) string {
	q := query
	if dialect == Postgres {
		if insertOrIgnoreRE.MatchString(q) {
			q = insertOrIgnoreRE.ReplaceAllString(q, "INSERT INTO")
			q = strings.TrimRight(q, " \t\n\r;")
			q += " ON CONFLICT DO NOTHING"
		}
		q = rebindPostgres(q)
	}
	return q
}

func rebindPostgres(query string) string {
	var b strings.Builder
	b.Grow(len(query) + 8)
	n := 0
	for i := 0; i < len(query); i++ {
		if query[i] == '?' {
			n++
			b.WriteByte('$')
			b.WriteString(strconv.Itoa(n))
			continue
		}
		b.WriteByte(query[i])
	}
	return b.String()
}

func parseURL(databaseURL string) (Dialect, string, error) {
	raw := strings.TrimSpace(databaseURL)
	if raw == "" {
		return 0, "", fmt.Errorf("database url is empty")
	}

	lower := strings.ToLower(raw)
	if strings.HasPrefix(lower, "postgres://") || strings.HasPrefix(lower, "postgresql://") {
		return Postgres, raw, nil
	}

	if strings.HasPrefix(lower, "sqlite://") {
		path, err := sqlitePath(raw)
		if err != nil {
			return 0, "", err
		}
		return SQLite, path, nil
	}

	// Convenience: bare filesystem path → SQLite.
	return SQLite, raw, nil
}

func sqlitePath(databaseURL string) (string, error) {
	u, err := url.Parse(databaseURL)
	if err != nil {
		return "", fmt.Errorf("parse database url: %w", err)
	}
	path := u.Path
	if u.Host != "" && u.Path != "" && u.Path != "/" {
		path = u.Host + u.Path
	} else if u.Host != "" && (u.Path == "" || u.Path == "/") {
		path = u.Host
	}
	if path == "" {
		return "", fmt.Errorf("sqlite url missing path")
	}
	return path, nil
}

func (d *DB) runMigrations() error {
	var createSQL string
	if d.Dialect == Postgres {
		createSQL = `
			CREATE TABLE IF NOT EXISTS schema_migrations (
				version TEXT PRIMARY KEY,
				applied_at TEXT NOT NULL DEFAULT (to_char(NOW() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.MS"Z"'))
			)`
	} else {
		createSQL = `
			CREATE TABLE IF NOT EXISTS schema_migrations (
				version TEXT PRIMARY KEY,
				applied_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
			)`
	}
	if _, err := d.SQL.Exec(createSQL); err != nil {
		return fmt.Errorf("schema_migrations: %w", err)
	}

	dir := "migrations/" + d.Dialect.String()
	entries, err := migrationsFS.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("read migrations: %w", err)
	}

	var ups []string
	for _, e := range entries {
		name := e.Name()
		if strings.HasSuffix(name, ".up.sql") {
			ups = append(ups, name)
		}
	}
	sort.Strings(ups)

	for _, name := range ups {
		version := strings.TrimSuffix(name, ".up.sql")
		var exists int
		if err := d.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version = ?`, version).Scan(&exists); err != nil {
			return err
		}
		if exists > 0 {
			continue
		}

		body, err := migrationsFS.ReadFile(dir + "/" + name)
		if err != nil {
			return fmt.Errorf("read %s: %w", name, err)
		}
		tx, err := d.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.SQL.Exec(string(body)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("apply %s: %w", name, err)
		}
		if _, err := tx.Exec(`INSERT INTO schema_migrations (version) VALUES (?)`, version); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("record %s: %w", name, err)
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// Exec executes a query without context.
func (d *DB) Exec(query string, args ...any) (sql.Result, error) {
	return d.SQL.Exec(d.Rewrite(query), args...)
}

// ExecContext executes a query.
func (d *DB) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return d.SQL.ExecContext(ctx, d.Rewrite(query), args...)
}

// QueryContext runs a query returning rows.
func (d *DB) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return d.SQL.QueryContext(ctx, d.Rewrite(query), args...)
}

// QueryRow runs a single-row query without context.
func (d *DB) QueryRow(query string, args ...any) *sql.Row {
	return d.SQL.QueryRow(d.Rewrite(query), args...)
}

// QueryRowContext runs a single-row query.
func (d *DB) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return d.SQL.QueryRowContext(ctx, d.Rewrite(query), args...)
}

// Begin starts a transaction.
func (d *DB) Begin() (*Tx, error) {
	tx, err := d.SQL.Begin()
	if err != nil {
		return nil, err
	}
	return &Tx{SQL: tx, Dialect: d.Dialect}, nil
}

// BeginTx starts a transaction with options.
func (d *DB) BeginTx(ctx context.Context, opts *sql.TxOptions) (*Tx, error) {
	tx, err := d.SQL.BeginTx(ctx, opts)
	if err != nil {
		return nil, err
	}
	return &Tx{SQL: tx, Dialect: d.Dialect}, nil
}

// ExecInsertID runs an INSERT and returns the new row id (RETURNING on Postgres).
func (d *DB) ExecInsertID(ctx context.Context, query string, args ...any) (int64, error) {
	return execInsertID(ctx, d.Dialect, d.SQL, query, args...)
}

// Exec executes within the transaction.
func (t *Tx) Exec(query string, args ...any) (sql.Result, error) {
	return t.SQL.Exec(t.Rewrite(query), args...)
}

// ExecContext executes within the transaction.
func (t *Tx) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return t.SQL.ExecContext(ctx, t.Rewrite(query), args...)
}

// QueryContext runs a query within the transaction.
func (t *Tx) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return t.SQL.QueryContext(ctx, t.Rewrite(query), args...)
}

// QueryRowContext runs a single-row query within the transaction.
func (t *Tx) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return t.SQL.QueryRowContext(ctx, t.Rewrite(query), args...)
}

// ExecInsertID runs an INSERT in the transaction and returns the new row id.
func (t *Tx) ExecInsertID(ctx context.Context, query string, args ...any) (int64, error) {
	return execInsertID(ctx, t.Dialect, t.SQL, query, args...)
}

// Commit commits the transaction.
func (t *Tx) Commit() error { return t.SQL.Commit() }

// Rollback rolls back the transaction.
func (t *Tx) Rollback() error { return t.SQL.Rollback() }

type execQuerier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func execInsertID(ctx context.Context, dialect Dialect, q execQuerier, query string, args ...any) (int64, error) {
	rewritten := rewrite(dialect, query)
	if dialect == Postgres {
		qstr := strings.TrimRight(rewritten, " \t\n\r;")
		if !strings.Contains(strings.ToUpper(qstr), "RETURNING") {
			qstr += " RETURNING id"
		}
		var id int64
		if err := q.QueryRowContext(ctx, qstr, args...).Scan(&id); err != nil {
			return 0, err
		}
		return id, nil
	}
	res, err := q.ExecContext(ctx, rewritten, args...)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// WithTx runs fn inside a transaction.
func WithTx(ctx context.Context, d *DB, fn func(tx *Tx) error) error {
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}
