ALTER TABLE checks ADD COLUMN incident_logging_enabled INTEGER NOT NULL DEFAULT 1;
ALTER TABLE incidents ADD COLUMN severity TEXT NOT NULL DEFAULT 'major';
ALTER TABLE incidents ADD COLUMN peak_severity TEXT NOT NULL DEFAULT 'major';
ALTER TABLE incident_updates ADD COLUMN severity TEXT;
