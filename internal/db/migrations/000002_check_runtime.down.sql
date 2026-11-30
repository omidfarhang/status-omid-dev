DROP INDEX IF EXISTS checks_state_idx;
DROP INDEX IF EXISTS check_runtime_agent_id_idx;
DROP TABLE IF EXISTS check_runtime;
-- SQLite cannot DROP COLUMN portably in older versions; leave checks.state if needed.
