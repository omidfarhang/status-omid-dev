ALTER TABLE alert_rules ADD COLUMN agent_id INTEGER REFERENCES agents(id) ON DELETE CASCADE;

INSERT INTO alert_rules (name, triggers_json, channel_ids_json, cooldown_sec, enabled, agent_id)
SELECT 'Agent health: ' || name, '["agent_health"]', json_extract(health_settings_json, '$.channel_ids'), 300, 1, id
FROM agents
WHERE json_array_length(health_settings_json, '$.channel_ids') > 0;
