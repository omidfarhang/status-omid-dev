-- Revert to single status page (id = 1). Keeps the default page's content.
PRAGMA foreign_keys=OFF;

CREATE TABLE status_page_old (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    title TEXT NOT NULL DEFAULT 'Status',
    blurb TEXT NOT NULL DEFAULT '',
    settings_json TEXT NOT NULL DEFAULT '{}'
);

INSERT INTO status_page_old (id, title, blurb, settings_json)
SELECT 1, title, blurb, settings_json
FROM status_page
WHERE is_default = 1
LIMIT 1;

-- If somehow no default, take any row.
INSERT INTO status_page_old (id, title, blurb, settings_json)
SELECT 1, title, blurb, settings_json
FROM status_page
WHERE NOT EXISTS (SELECT 1 FROM status_page_old)
LIMIT 1;

DELETE FROM status_page_checks
WHERE status_page_id NOT IN (SELECT id FROM status_page WHERE is_default = 1)
   OR status_page_id NOT IN (SELECT id FROM status_page_old);

UPDATE status_page_checks SET status_page_id = 1;

DROP TABLE status_page;
ALTER TABLE status_page_old RENAME TO status_page;

PRAGMA foreign_keys=ON;
