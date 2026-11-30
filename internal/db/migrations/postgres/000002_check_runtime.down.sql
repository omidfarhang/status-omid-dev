DROP INDEX IF EXISTS checks_state_idx;
DROP INDEX IF EXISTS check_runtime_agent_id_idx;
DROP TABLE IF EXISTS check_runtime;
ALTER TABLE checks DROP COLUMN IF EXISTS state;
