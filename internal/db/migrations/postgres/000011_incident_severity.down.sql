ALTER TABLE incident_updates DROP COLUMN severity;
ALTER TABLE incidents DROP COLUMN peak_severity;
ALTER TABLE incidents DROP COLUMN severity;
ALTER TABLE checks DROP COLUMN incident_logging_enabled;
