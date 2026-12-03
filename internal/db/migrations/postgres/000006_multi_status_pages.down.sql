-- Revert to single status page (id = 1). Keeps the default page's content.
DELETE FROM status_page_checks
WHERE status_page_id NOT IN (
    SELECT id FROM status_page WHERE is_default = 1 ORDER BY id ASC LIMIT 1
);

DELETE FROM status_page
WHERE id NOT IN (
    SELECT id FROM status_page WHERE is_default = 1 ORDER BY id ASC LIMIT 1
);

UPDATE status_page_checks SET status_page_id = 1;
UPDATE status_page SET id = 1 WHERE id <> 1;

ALTER TABLE status_page ALTER COLUMN id DROP DEFAULT;
DROP SEQUENCE IF EXISTS status_page_id_seq;

DROP INDEX IF EXISTS status_page_custom_host_uidx;
DROP INDEX IF EXISTS status_page_slug_uidx;

ALTER TABLE status_page DROP COLUMN IF EXISTS favicon_url;
ALTER TABLE status_page DROP COLUMN IF EXISTS logo_url;
ALTER TABLE status_page DROP COLUMN IF EXISTS custom_host;
ALTER TABLE status_page DROP COLUMN IF EXISTS is_default;
ALTER TABLE status_page DROP COLUMN IF EXISTS slug;

ALTER TABLE status_page ADD CONSTRAINT status_page_id_check CHECK (id = 1);
