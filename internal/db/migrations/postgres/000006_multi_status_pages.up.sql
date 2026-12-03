-- Multiple public status pages: slug, default flag, optional custom host, branding.
ALTER TABLE status_page DROP CONSTRAINT IF EXISTS status_page_id_check;

ALTER TABLE status_page ADD COLUMN IF NOT EXISTS slug TEXT;
ALTER TABLE status_page ADD COLUMN IF NOT EXISTS is_default INTEGER NOT NULL DEFAULT 0;
ALTER TABLE status_page ADD COLUMN IF NOT EXISTS custom_host TEXT;
ALTER TABLE status_page ADD COLUMN IF NOT EXISTS logo_url TEXT NOT NULL DEFAULT '';
ALTER TABLE status_page ADD COLUMN IF NOT EXISTS favicon_url TEXT NOT NULL DEFAULT '';

UPDATE status_page
SET slug = 'default', is_default = 1
WHERE id = 1 AND (slug IS NULL OR slug = '');

UPDATE status_page
SET slug = 'page-' || id::text
WHERE slug IS NULL OR slug = '';

ALTER TABLE status_page ALTER COLUMN slug SET NOT NULL;

CREATE UNIQUE INDEX IF NOT EXISTS status_page_slug_uidx ON status_page(slug);
CREATE UNIQUE INDEX IF NOT EXISTS status_page_custom_host_uidx
    ON status_page(custom_host)
    WHERE custom_host IS NOT NULL AND custom_host <> '';

CREATE SEQUENCE IF NOT EXISTS status_page_id_seq;
SELECT setval(
    'status_page_id_seq',
    GREATEST(COALESCE((SELECT MAX(id) FROM status_page), 1), 1)
);
ALTER TABLE status_page ALTER COLUMN id SET DEFAULT nextval('status_page_id_seq');
ALTER SEQUENCE status_page_id_seq OWNED BY status_page.id;
