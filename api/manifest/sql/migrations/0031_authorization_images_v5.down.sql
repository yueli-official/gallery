DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM authorization_instances
         WHERE instance_key LIKE 'gallery:%'
           AND (catalog_version <> 5
                OR catalog_digest <> 'a5ce60d4b722d17bcedbf670a0789601e8ed5c0adfcef99673a8d4b481504792')
    ) THEN
        RAISE EXCEPTION 'Gallery authorization catalog is not at the expected v5 digest';
    END IF;
END
$$;

-- Restore only original grants. Do not confer editorial permissions on a
-- different policy created after the upgrade.
INSERT INTO authorization_policy_bindings
SELECT prior.* FROM gallery_retired_policy_bindings AS prior
JOIN authorization_policy_revisions AS policy USING (instance_key, revision);

INSERT INTO authorization_projection_rules
SELECT prior.* FROM gallery_retired_projection_rules AS prior
JOIN authorization_instances AS instances USING (instance_key)
WHERE instances.active_policy_revision = prior.policy_revision;

DROP TABLE gallery_retired_projection_rules;
DROP TABLE gallery_retired_policy_bindings;

UPDATE authorization_instances
   SET catalog_version = 4,
       catalog_digest = '425cad0b712884350e16a98c42fc3d0b161dd62f6f8b4cacc8ff4e4042a10d5a',
       updated_at = NOW()
 WHERE instance_key LIKE 'gallery:%'
   AND catalog_version = 5
   AND catalog_digest = 'a5ce60d4b722d17bcedbf670a0789601e8ed5c0adfcef99673a8d4b481504792';
