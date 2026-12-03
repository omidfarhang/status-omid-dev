-- Speeds retention DELETE WHERE checked_at < ? (batch pruner).
CREATE INDEX results_checked_at_idx ON results(checked_at);

-- Speeds pruning resolved incidents by age.
CREATE INDEX incidents_status_resolved_idx ON incidents(status, resolved_at);
