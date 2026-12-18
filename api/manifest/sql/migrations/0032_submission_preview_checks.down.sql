-- Preserve pending submissions as work for the prior processor on rollback.
UPDATE gallery_submissions
   SET processing_state = 'queued', failure_code = '', updated_at = now()
 WHERE outcome = 'pending' AND processing_state = 'failed'
   AND failure_code = 'preview_generation_failed';

DROP INDEX ix_submission_preview_due;
ALTER TABLE gallery_submissions
    DROP COLUMN preview_check_at,
    DROP COLUMN preview_check_attempt;
