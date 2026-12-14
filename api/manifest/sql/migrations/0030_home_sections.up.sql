-- Preserve the retired section's configuration for rollback. Collection content
-- and private favorites are independent of homepage placement.
CREATE TABLE gallery_retired_home_sections (LIKE gallery_home_sections);
WITH retired AS (
    DELETE FROM gallery_home_sections WHERE section_key = 'collections'
    RETURNING *
)
INSERT INTO gallery_retired_home_sections SELECT * FROM retired;

ALTER TABLE gallery_home_sections
    DROP CONSTRAINT gallery_home_sections_section_key_check,
    ADD CONSTRAINT gallery_home_sections_section_key_check
        CHECK (section_key IN ('random', 'latest', 'trending'));

-- Move the old 0..3 positions out of the unique key range before compacting.
UPDATE gallery_home_sections SET position = position + 10;
WITH ordered AS (
    SELECT site_key, section_key, row_number() OVER (PARTITION BY site_key ORDER BY position) - 1 AS slot
    FROM gallery_home_sections
)
UPDATE gallery_home_sections AS active SET position = ordered.slot
FROM ordered
WHERE active.site_key = ordered.site_key AND active.section_key = ordered.section_key;
