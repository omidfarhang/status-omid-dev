package ha

import (
	"context"
	"database/sql"
	"log"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/db"
)

type elector struct {
	db       *db.DB
	interval time.Duration
	tracker  *Tracker
}

func (e *elector) run(ctx context.Context, onLead func(context.Context)) {
	for {
		if ctx.Err() != nil {
			return
		}

		conn, ok, err := e.tryAcquire(ctx)
		if err != nil {
			log.Printf("ha: acquire leader lock: %v", err)
			if !sleep(ctx, e.interval) {
				return
			}
			continue
		}
		if !ok {
			e.tracker.SetLeader(false)
			if !sleep(ctx, e.interval) {
				return
			}
			continue
		}

		log.Printf("ha: acquired leader lock (instance=%s)", e.tracker.InstanceID())
		e.tracker.SetLeader(true)

		leadCtx, cancel := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() {
			defer close(done)
			onLead(leadCtx)
		}()

		e.hold(ctx, conn)
		cancel()
		<-done

		e.tracker.SetLeader(false)
		unlockCtx, unlockCancel := context.WithTimeout(context.Background(), 2*time.Second)
		_, _ = conn.ExecContext(unlockCtx, `SELECT pg_advisory_unlock($1)`, LeaderLockKey)
		unlockCancel()
		_ = conn.Close()
		log.Printf("ha: released leader lock (instance=%s)", e.tracker.InstanceID())

		if ctx.Err() != nil {
			return
		}
		if !sleep(ctx, time.Second) {
			return
		}
	}
}

func (e *elector) tryAcquire(ctx context.Context) (*sql.Conn, bool, error) {
	conn, err := e.db.SQL.Conn(ctx)
	if err != nil {
		return nil, false, err
	}

	var ok bool
	// Dedicated *sql.Conn — Postgres $N placeholders (bypasses db.Rewrite).
	err = conn.QueryRowContext(ctx, `SELECT pg_try_advisory_lock($1)`, LeaderLockKey).Scan(&ok)
	if err != nil {
		_ = conn.Close()
		return nil, false, err
	}
	if !ok {
		_ = conn.Close()
		return nil, false, nil
	}
	return conn, true, nil
}

// hold keeps the lock connection alive until ctx ends or the session dies.
// Postgres releases the advisory lock when the backend session closes.
func (e *elector) hold(ctx context.Context, conn *sql.Conn) {
	ticker := time.NewTicker(e.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			pingCtx, cancel := context.WithTimeout(ctx, e.interval)
			err := conn.PingContext(pingCtx)
			cancel()
			if err != nil {
				log.Printf("ha: leader connection lost: %v", err)
				return
			}
		}
	}
}

func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
