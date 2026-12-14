ALTER TABLE gallery_home_sections
    DROP CONSTRAINT gallery_home_sections_section_key_check,
    ADD CONSTRAINT gallery_home_sections_section_key_check
        CHECK (section_key IN ('random', 'collections', 'latest', 'trending'));

-- Leave room at the original position, or the old bootstrap slot on new sites.
UPDATE gallery_home_sections SET position = position + 10;
UPDATE gallery_home_sections AS active
SET position = position - 10 + CASE WHEN position - 10 >= COALESCE((
    SELECT retired.position FROM gallery_retired_home_sections AS retired
    WHERE retired.site_key = active.site_key
), 1) THEN 1 ELSE 0 END;

INSERT INTO gallery_home_sections
SELECT retired.* FROM gallery_retired_home_sections AS retired
JOIN gallery_site_settings AS site ON site.site_key = retired.site_key;
DROP TABLE gallery_retired_home_sections;
