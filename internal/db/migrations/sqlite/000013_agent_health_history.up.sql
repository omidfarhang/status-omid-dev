CREATE TABLE agent_health_samples (
    agent_id INTEGER NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
    bucket BIGINT NOT NULL,
    sample_json TEXT NOT NULL,
    PRIMARY KEY (agent_id, bucket)
);
CREATE INDEX agent_health_samples_bucket_idx ON agent_health_samples(bucket);
