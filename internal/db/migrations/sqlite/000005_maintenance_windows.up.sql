-- Scheduled maintenance windows (calendar); coexist with per-check mute_until.
CREATE TABLE maintenance_windows (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    title TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    starts_at TEXT NOT NULL,
    ends_at TEXT NOT NULL,
    timezone TEXT NOT NULL DEFAULT 'UTC',
    recurrence TEXT NOT NULL DEFAULT '',
    recurrence_until TEXT,
    enabled INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

CREATE TABLE maintenance_window_checks (
    window_id INTEGER NOT NULL REFERENCES maintenance_windows(id) ON DELETE CASCADE,
    check_id INTEGER NOT NULL REFERENCES checks(id) ON DELETE CASCADE,
    PRIMARY KEY (window_id, check_id)
);

CREATE INDEX maintenance_windows_ends_at_idx ON maintenance_windows(ends_at);
CREATE INDEX maintenance_windows_starts_at_idx ON maintenance_windows(starts_at);
CREATE INDEX maintenance_window_checks_check_id_idx ON maintenance_window_checks(check_id);
