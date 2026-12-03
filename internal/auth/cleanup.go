package auth

import (
	"context"
	"log"
	"time"
)

const sessionCleanupInterval = time.Hour

// StartSessionCleanup periodically deletes expired admin sessions.
// Blocks until ctx is cancelled.
func StartSessionCleanup(ctx context.Context, st *Store) {
	if st == nil {
		return
	}
	run := func() {
		if err := st.DeleteExpiredSessions(ctx); err != nil {
			log.Printf("session cleanup: %v", err)
		}
		if err := st.DeleteExpiredMFAPending(ctx); err != nil {
			log.Printf("mfa pending cleanup: %v", err)
		}
		if err := st.DeleteExpiredWebAuthnSessions(ctx); err != nil {
			log.Printf("webauthn session cleanup: %v", err)
		}
		if err := st.DeleteExpiredOIDCLoginStates(ctx); err != nil {
			log.Printf("oidc state cleanup: %v", err)
		}
	}
	run()
	ticker := time.NewTicker(sessionCleanupInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			run()
		}
	}
}
