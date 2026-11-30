DROP INDEX IF EXISTS agents_team_id_idx;
DROP INDEX IF EXISTS checks_team_id_idx;
-- SQLite cannot drop columns added in prior migrations reliably across versions;
-- leave team_id columns in place on downgrade.
DROP INDEX IF EXISTS team_members_user_id_idx;
DROP TABLE IF EXISTS team_members;
DROP TABLE IF EXISTS teams;
DROP INDEX IF EXISTS users_provider_subject_uidx;
