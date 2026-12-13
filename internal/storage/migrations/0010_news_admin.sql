-- Admin API news (docs/admin-api.md): an item's language ('' for all) and last
-- change; updated_by is NULL for rows written before the API or by the CLI.
ALTER TABLE news
    ADD COLUMN locale text NOT NULL DEFAULT '',
    ADD COLUMN updated_at timestamptz,
    ADD COLUMN updated_by text;
UPDATE news SET updated_at = created;
ALTER TABLE news
    ALTER COLUMN updated_at SET NOT NULL,
    ALTER COLUMN updated_at SET DEFAULT now();
