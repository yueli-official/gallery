DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM authorization_instances
         WHERE instance_key LIKE 'gallery:%'
           AND (catalog_version <> 4
                OR catalog_digest <> '425cad0b712884350e16a98c42fc3d0b161dd62f6f8b4cacc8ff4e4042a10d5a')
    ) THEN
        RAISE EXCEPTION 'Gallery authorization catalog is not at the expected v4 digest';
    END IF;
END
$$;

-- Retire only the two editorial capabilities. Keep all memberships, grants,
-- policy versions, historical decisions and other permissions unchanged.
CREATE TABLE gallery_retired_policy_bindings (LIKE authorization_policy_bindings);
WITH retired AS (
    DELETE FROM authorization_policy_bindings
     WHERE instance_key LIKE 'gallery:%'
       AND capability_key IN ('gallery.collection.read', 'gallery.collection.manage')
    RETURNING *
)
INSERT INTO gallery_retired_policy_bindings SELECT * FROM retired;

CREATE TABLE gallery_retired_projection_rules (LIKE authorization_projection_rules);
WITH retired AS (
    DELETE FROM authorization_projection_rules
     WHERE instance_key LIKE 'gallery:%'
       AND capability_key IN ('gallery.collection.read', 'gallery.collection.manage')
    RETURNING *
)
INSERT INTO gallery_retired_projection_rules SELECT * FROM retired;

UPDATE authorization_instances
   SET catalog_version = 5,
       catalog_digest = 'a5ce60d4b722d17bcedbf670a0789601e8ed5c0adfcef99673a8d4b481504792',
       updated_at = NOW()
 WHERE instance_key LIKE 'gallery:%'
   AND catalog_version = 4
   AND catalog_digest = '425cad0b712884350e16a98c42fc3d0b161dd62f6f8b4cacc8ff4e4042a10d5a';
