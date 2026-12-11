ALTER TABLE agents ADD COLUMN health_sampled_at BIGINT;
ALTER TABLE agents ADD COLUMN health_json TEXT;

CREATE TABLE agent_health_episodes (
    agent_id INTEGER NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
    condition TEXT NOT NULL,
    episode TEXT NOT NULL,
    phase TEXT NOT NULL,
    summary TEXT NOT NULL,
    PRIMARY KEY (agent_id, condition)
);
