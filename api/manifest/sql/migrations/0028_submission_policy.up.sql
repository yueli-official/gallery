ALTER TABLE gallery_site_settings
 ADD COLUMN submission_mode text NOT NULL DEFAULT 'admin' CHECK (submission_mode IN ('guest', 'user', 'admin')),
 ADD COLUMN guest_submission_daily_limit integer NOT NULL DEFAULT 1 CHECK (guest_submission_daily_limit BETWEEN 1 AND 1000),
 ADD COLUMN user_submission_daily_limit integer NOT NULL DEFAULT 3 CHECK (user_submission_daily_limit BETWEEN 1 AND 1000),
 ADD COLUMN admin_submission_daily_limit integer NOT NULL DEFAULT 9999 CHECK (admin_submission_daily_limit BETWEEN 1 AND 9999);

INSERT INTO submission_quota_events (account_id, admitted_at)
SELECT 'guest:' || subject_id, created_at FROM gallery_submissions
WHERE subject_kind = 'guest' AND created_at > now() - interval '24 hours';
