DROP TABLE agent_health_episodes;
ALTER TABLE agents DROP COLUMN health_json;
ALTER TABLE agents DROP COLUMN health_sampled_at;
