CREATE TABLE submission_quota_events (
    account_id text NOT NULL,
    admitted_at timestamptz NOT NULL
);
CREATE INDEX submission_quota_account_time
    ON submission_quota_events (account_id, admitted_at);

-- All API instances serialize admissions for the same local account.
CREATE FUNCTION consume_submission_quota(actor text, allowance integer)
RETURNS boolean LANGUAGE plpgsql VOLATILE AS $$
DECLARE
    admitted timestamptz;
BEGIN
    IF actor IS NULL OR actor = '' OR allowance IS NULL OR allowance <= 0 THEN
        RAISE EXCEPTION 'invalid submission quota input';
    END IF;
    PERFORM pg_advisory_xact_lock(hashtextextended('submission-quota:' || actor, 0));
    admitted := clock_timestamp();
    DELETE FROM submission_quota_events
        WHERE account_id = actor AND admitted_at <= admitted - interval '24 hours';
    IF (SELECT count(*) FROM submission_quota_events WHERE account_id = actor) >= allowance THEN
        RETURN false;
    END IF;
    INSERT INTO submission_quota_events (account_id, admitted_at) VALUES (actor, admitted);
    RETURN true;
END;
$$;


INSERT INTO submission_quota_events (account_id, admitted_at)
SELECT subject_id, created_at FROM gallery_submissions
WHERE subject_kind = 'user' AND created_at > now() - interval '24 hours';
