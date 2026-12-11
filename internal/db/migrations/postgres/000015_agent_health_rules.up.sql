ALTER TABLE alert_rules ADD COLUMN agent_id BIGINT REFERENCES agents(id) ON DELETE CASCADE;

INSERT INTO alert_rules (name, triggers_json, channel_ids_json, cooldown_sec, enabled, agent_id)
SELECT 'Agent health: ' || name, '["agent_health"]', (health_settings_json::jsonb -> 'channel_ids')::text, 300, 1, id
FROM agents
WHERE jsonb_array_length(health_settings_json::jsonb -> 'channel_ids') > 0;
