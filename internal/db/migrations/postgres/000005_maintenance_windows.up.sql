-- Scheduled maintenance windows (calendar); coexist with per-check mute_until.
CREATE TABLE IF NOT EXISTS maintenance_windows (
    id BIGSERIAL PRIMARY KEY,
    title TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    starts_at TEXT NOT NULL,
    ends_at TEXT NOT NULL,
    timezone TEXT NOT NULL DEFAULT 'UTC',
    recurrence TEXT NOT NULL DEFAULT '',
    recurrence_until TEXT,
    enabled INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL DEFAULT (to_char(NOW() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.MS"Z"'))
);

CREATE TABLE IF NOT EXISTS maintenance_window_checks (
    window_id BIGINT NOT NULL REFERENCES maintenance_windows(id) ON DELETE CASCADE,
    check_id BIGINT NOT NULL REFERENCES checks(id) ON DELETE CASCADE,
    PRIMARY KEY (window_id, check_id)
);

CREATE INDEX IF NOT EXISTS maintenance_windows_ends_at_idx ON maintenance_windows(ends_at);
CREATE INDEX IF NOT EXISTS maintenance_windows_starts_at_idx ON maintenance_windows(starts_at);
CREATE INDEX IF NOT EXISTS maintenance_window_checks_check_id_idx ON maintenance_window_checks(check_id);
