// Package ha provides distributed main-replica coordination on shared Postgres:
// leader election for singleton workers and config-change fan-out for agent WS hubs.
package ha

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/omidfarhang/status-omid-dev/internal/db"
)

// Advisory lock key for the singleton "main worker" role (local checker,
// offline sweeper, retention, session cleanup). Stable across releases.
const LeaderLockKey int64 = 0x53746174757301 // "Status" + 0x01

const (
	// DefaultElectionInterval is how often standbys try the lock and the
	// leader verifies its session is still alive.
	DefaultElectionInterval = 5 * time.Second

	// ConfigNotifyChannel is the Postgres LISTEN/NOTIFY channel for config pushes.
	ConfigNotifyChannel = "status_config_change"
)

// Options configures HA behavior for one process.
type Options struct {
	Enabled    bool
	InstanceID string
	// ElectionInterval defaults to DefaultElectionInterval when <= 0.
	ElectionInterval time.Duration
}

// ResolveInstanceID returns a non-empty instance id (env, hostname, or random).
func ResolveInstanceID(explicit string) string {
	if id := strings.TrimSpace(explicit); id != "" {
		return id
	}
	if h, err := os.Hostname(); err == nil && strings.TrimSpace(h) != "" {
		return strings.TrimSpace(h)
	}
	return "status-" + uuid.NewString()[:8]
}

// ValidateForDB ensures HA is only enabled with Postgres.
func ValidateForDB(opts Options, dialect db.Dialect) error {
	if !opts.Enabled {
		return nil
	}
	if dialect != db.Postgres {
		return fmt.Errorf("HA_ENABLED requires Postgres DATABASE_URL (SQLite is single-node only)")
	}
	return nil
}

// Status is a snapshot for health endpoints.
type Status struct {
	Enabled    bool   `json:"ha_enabled"`
	InstanceID string `json:"instance_id"`
	Leader     bool   `json:"leader"`
	Dialect    string `json:"dialect"`
}

// Tracker reports whether this process currently holds leadership.
type Tracker struct {
	enabled    bool
	instanceID string
	dialect    string
	leader     atomic.Bool
}

// NewTracker creates a leadership status tracker.
func NewTracker(opts Options, dialect db.Dialect) *Tracker {
	t := &Tracker{
		enabled:    opts.Enabled,
		instanceID: ResolveInstanceID(opts.InstanceID),
		dialect:    dialect.String(),
	}
	if !opts.Enabled {
		// Single-node: always "leader" for health reporting.
		t.leader.Store(true)
	}
	return t
}

// InstanceID returns the resolved instance identity.
func (t *Tracker) InstanceID() string {
	if t == nil {
		return ""
	}
	return t.instanceID
}

// SetLeader updates the leadership bit (used by the elector).
func (t *Tracker) SetLeader(v bool) {
	if t == nil {
		return
	}
	t.leader.Store(v)
}

// IsLeader reports whether this replica should run singleton workers.
func (t *Tracker) IsLeader() bool {
	if t == nil {
		return true
	}
	return t.leader.Load()
}

// Snapshot returns health/status JSON fields.
func (t *Tracker) Snapshot() Status {
	if t == nil {
		return Status{Leader: true, Dialect: "sqlite"}
	}
	return Status{
		Enabled:    t.enabled,
		InstanceID: t.instanceID,
		Leader:     t.leader.Load(),
		Dialect:    t.dialect,
	}
}

// RunLeader runs onLead whenever this process holds (or always holds, when HA
// is disabled) the singleton role. onLead's context is cancelled on demotion
// or when parent ctx ends. Blocks until parent ctx is done.
func RunLeader(ctx context.Context, d *db.DB, opts Options, tracker *Tracker, onLead func(context.Context)) {
	if tracker == nil {
		tracker = NewTracker(opts, d.Dialect)
	}
	interval := opts.ElectionInterval
	if interval <= 0 {
		interval = DefaultElectionInterval
	}

	if !opts.Enabled || d.Dialect != db.Postgres {
		tracker.SetLeader(true)
		leadCtx, cancel := context.WithCancel(ctx)
		defer cancel()
		onLead(leadCtx)
		<-ctx.Done()
		tracker.SetLeader(false)
		return
	}

	e := &elector{
		db:       d,
		interval: interval,
		tracker:  tracker,
	}
	e.run(ctx, onLead)
}
