DELETE FROM alert_rules WHERE agent_id IS NOT NULL OR triggers_json = '["agent_health"]';
ALTER TABLE alert_rules DROP COLUMN agent_id;
