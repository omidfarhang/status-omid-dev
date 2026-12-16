ALTER TABLE incidents ADD COLUMN failure_scope TEXT NOT NULL DEFAULT '';
ALTER TABLE incidents ADD COLUMN peak_failure_scope TEXT NOT NULL DEFAULT '';
