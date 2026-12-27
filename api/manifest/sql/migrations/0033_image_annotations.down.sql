-- Reverting an import requires restoring the matching database backup.
-- Do not silently drop edited annotations or used classification identities.
DO $$ BEGIN
    IF EXISTS (SELECT 1 FROM gallery_annotation_history) OR EXISTS (SELECT 1 FROM gallery_annotation_terms) THEN
        RAISE EXCEPTION 'restore the pre-annotation backup before rollback';
    END IF;
END $$;
DROP FUNCTION gallery_seed_annotation_choices();
DROP TABLE gallery_annotation_setup;
DROP VIEW gallery_feature_facts, gallery_feature_terms, gallery_feature_leaves, gallery_current_annotations;
DROP TABLE gallery_annotation_links, gallery_image_annotations, gallery_annotation_history, gallery_annotation_terms;
-- The optional leaf choices are ordinary classification data and may be in use.
