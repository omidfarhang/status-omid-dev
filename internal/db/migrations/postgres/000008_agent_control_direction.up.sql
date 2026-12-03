-- Per-agent control direction: main→agent (default for new) or agent→main.
-- Existing agents keep agent_to_main so outbound installs keep working.
-- token_secret stores plaintext enrollment token for main→agent dialing.

ALTER TABLE agents ADD COLUMN IF NOT EXISTS control_direction TEXT NOT NULL DEFAULT 'main_to_agent';
ALTER TABLE agents ADD COLUMN IF NOT EXISTS control_address TEXT;
ALTER TABLE agents ADD COLUMN IF NOT EXISTS token_secret TEXT;

UPDATE agents SET control_direction = 'agent_to_main';
