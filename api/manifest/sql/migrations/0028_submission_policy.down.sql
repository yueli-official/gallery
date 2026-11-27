DELETE FROM submission_quota_events WHERE account_id LIKE 'guest:%';

ALTER TABLE gallery_site_settings
 DROP COLUMN submission_mode,
 DROP COLUMN guest_submission_daily_limit,
 DROP COLUMN user_submission_daily_limit,
 DROP COLUMN admin_submission_daily_limit;
