-- Speeds GetAgentByTokenHash; UNIQUE allows multiple NULLs (local agent has no token).
CREATE UNIQUE INDEX IF NOT EXISTS agents_token_hash_uidx ON agents(token_hash);
