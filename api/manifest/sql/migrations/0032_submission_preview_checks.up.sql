-- The renderer lives in Asset. Gallery only leases due status checks.
ALTER TABLE gallery_submissions
    ADD COLUMN preview_check_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN preview_check_attempt BIGINT NOT NULL DEFAULT 0;

CREATE INDEX ix_submission_preview_due ON gallery_submissions(preview_check_at, id)
    WHERE outcome = 'pending' AND (processing_state IN ('queued','processing')
        OR (processing_state = 'failed' AND failure_code = 'preview_generation_failed'));

-- A verified account did not waive the content safety check. Restore only
-- undecided rows that could neither be approved nor enter the review list.
UPDATE gallery_submissions
   SET review_state = 'pending', updated_at = now()
 WHERE outcome = 'pending' AND processing_state = 'ready' AND safety_state = 'uncertain'
   AND review_state = 'not_required' AND reviewed_at IS NULL AND image_id IS NULL;
