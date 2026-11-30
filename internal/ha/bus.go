package ha

import (
	"context"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/omidfarhang/status-omid-dev/internal/db"
)

// ConfigBus publishes and listens for cross-replica config-change signals so
// every agent WebSocket hub can push snapshots (not only the replica that
// handled the admin mutation).
type ConfigBus struct {
	db         *db.DB
	dsn        string
	instanceID string
	enabled    bool

	mu        sync.Mutex
	listeners []func()
}

// NewConfigBus returns a bus. When HA is disabled or the dialect is not
// Postgres, Publish is a no-op and Listen returns immediately.
func NewConfigBus(d *db.DB, databaseURL, instanceID string, enabled bool) *ConfigBus {
	return &ConfigBus{
		db:         d,
		dsn:        strings.TrimSpace(databaseURL),
		instanceID: instanceID,
		enabled:    enabled && d != nil && d.Dialect == db.Postgres,
	}
}

// OnConfigChange registers a callback invoked when another replica (or this
// one) publishes a config change. Safe to call before Listen.
func (b *ConfigBus) OnConfigChange(fn func()) {
	if b == nil || fn == nil {
		return
	}
	b.mu.Lock()
	b.listeners = append(b.listeners, fn)
	b.mu.Unlock()
}

// PublishConfigChange notifies all replicas via Postgres NOTIFY.
func (b *ConfigBus) PublishConfigChange(ctx context.Context) {
	if b == nil || !b.enabled || b.db == nil {
		return
	}
	payload := b.instanceID
	if payload == "" {
		payload = "unknown"
	}
	if _, err := b.db.ExecContext(ctx, `SELECT pg_notify(?, ?)`, ConfigNotifyChannel, payload); err != nil {
		log.Printf("ha: notify config change: %v", err)
	}
}

// Listen blocks until ctx is cancelled, invoking registered callbacks on each
// NOTIFY. Reconnects with backoff if the listen connection drops.
func (b *ConfigBus) Listen(ctx context.Context) {
	if b == nil || !b.enabled {
		<-ctx.Done()
		return
	}
	backoff := time.Second
	for {
		if ctx.Err() != nil {
			return
		}
		err := b.listenOnce(ctx)
		if ctx.Err() != nil {
			return
		}
		log.Printf("ha: config bus listen ended: %v; retrying in %s", err, backoff)
		if !sleep(ctx, backoff) {
			return
		}
		if backoff < 30*time.Second {
			backoff *= 2
		}
	}
}

func (b *ConfigBus) listenOnce(ctx context.Context) error {
	conn, err := pgx.Connect(ctx, b.dsn)
	if err != nil {
		return err
	}
	defer conn.Close(context.Background())

	if _, err := conn.Exec(ctx, "LISTEN "+ConfigNotifyChannel); err != nil {
		return err
	}
	log.Printf("ha: listening for config changes on %s", ConfigNotifyChannel)

	for {
		notification, err := conn.WaitForNotification(ctx)
		if err != nil {
			return err
		}
		if notification == nil {
			continue
		}
		// Skip echoes of our own Publish (local listeners already ran).
		if notification.Payload != "" && notification.Payload == b.instanceID {
			continue
		}
		b.fire()
	}
}

func (b *ConfigBus) fire() {
	b.mu.Lock()
	fns := append([]func(){}, b.listeners...)
	b.mu.Unlock()
	for _, fn := range fns {
		fn()
	}
}
