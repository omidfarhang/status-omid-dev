-- Multiple public status pages: slug, default flag, optional custom host, branding.
PRAGMA foreign_keys=OFF;

CREATE TABLE status_page_new (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    slug TEXT NOT NULL UNIQUE,
    title TEXT NOT NULL DEFAULT 'Status',
    blurb TEXT NOT NULL DEFAULT '',
    is_default INTEGER NOT NULL DEFAULT 0,
    custom_host TEXT,
    logo_url TEXT NOT NULL DEFAULT '',
    favicon_url TEXT NOT NULL DEFAULT '',
    settings_json TEXT NOT NULL DEFAULT '{}'
);

INSERT INTO status_page_new (id, slug, title, blurb, is_default, custom_host, logo_url, favicon_url, settings_json)
SELECT id, 'default', title, blurb, 1, NULL, '', '', settings_json
FROM status_page;

DROP TABLE status_page;
ALTER TABLE status_page_new RENAME TO status_page;

CREATE UNIQUE INDEX status_page_custom_host_uidx
    ON status_page(custom_host)
    WHERE custom_host IS NOT NULL AND custom_host != '';

PRAGMA foreign_keys=ON;
