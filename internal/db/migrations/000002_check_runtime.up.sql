-- Rolled-up check state (up|down|unknown|maintenance)
ALTER TABLE checks ADD COLUMN state TEXT NOT NULL DEFAULT 'unknown';

-- Per-(check, agent) consecutive counters and last outcome
CREATE TABLE check_runtime (
    check_id INTEGER NOT NULL REFERENCES checks(id) ON DELETE CASCADE,
    agent_id INTEGER NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
    consecutive_failures INTEGER NOT NULL DEFAULT 0,
    consecutive_successes INTEGER NOT NULL DEFAULT 0,
    last_ok INTEGER,
    last_latency_ms INTEGER,
    last_message TEXT,
    last_checked_at TEXT,
    PRIMARY KEY (check_id, agent_id)
);

CREATE INDEX check_runtime_agent_id_idx ON check_runtime(agent_id);
CREATE INDEX checks_state_idx ON checks(state);
