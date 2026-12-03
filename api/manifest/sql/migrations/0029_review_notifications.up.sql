-- Install in each participating product database, alongside its review_notification_pending view.
CREATE TABLE review_notification_dispatch (
    instance_key text NOT NULL,
    reference text NOT NULL,
    user_key text NOT NULL,
    route text NOT NULL,
    state text NOT NULL DEFAULT 'pending' CHECK (state IN ('pending','accepted','suppressed','failed')),
    attempts integer NOT NULL DEFAULT 0,
    claim uuid,
    last_error_code text NOT NULL DEFAULT '',
    notification_id text NOT NULL DEFAULT '',
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (instance_key, reference, user_key, route)
);
CREATE INDEX review_notification_due ON review_notification_dispatch(instance_key,next_attempt_at) WHERE state IN ('pending','suppressed');

-- Candidates only. The product authorizer decides whether each user can review this particular item.
CREATE VIEW review_notification_candidates AS
SELECT DISTINCT g.instance_key, CASE WHEN g.target_kind='group' THEN m.subject_id ELSE g.target_id END AS user_key
FROM authorization_grants g
LEFT JOIN authorization_group_members m ON g.target_kind='group' AND m.instance_key=g.instance_key AND m.group_id=g.target_id
    AND m.subject_kind='user' AND m.removed_at IS NULL
WHERE g.revoked_at IS NULL AND g.valid_from<=now() AND (g.expires_at IS NULL OR g.expires_at>now())
    AND (g.target_kind='user' OR m.subject_id IS NOT NULL);


CREATE VIEW review_notification_pending (instance_key,reference,scope_id,capability,resource_type,resource_id,relation_name,relation_user,label,action_path) AS
SELECT instance_key,'application/'||id,scope_id,'authorization.manage','','','','','角色申请','/manage/authorization'
FROM authorization_applications WHERE state='pending'
UNION ALL
SELECT i.instance_key,'submission/'||p.id::text,'gallery','gallery.submission.review','',p.id::text,'','','图库投稿','/manage/submissions'
FROM gallery_submissions p CROSS JOIN authorization_instances i WHERE review_state='pending' AND outcome='pending' AND processing_state='ready'
UNION ALL
SELECT i.instance_key,'case/'||p.id::text,'gallery','gallery.case.resolve','',p.id::text,'','','图库待处理案件','/manage/cases'
FROM gallery_cases p CROSS JOIN authorization_instances i WHERE status='open';
