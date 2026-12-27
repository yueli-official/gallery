-- Ordinary classification remains editable without round-tripping person data.
CREATE TABLE gallery_annotation_terms (
    key text PRIMARY KEY CHECK (key ~ '^ylf-[0-9]{4}$'),
    name text NOT NULL UNIQUE,
    dimension text NOT NULL,
    branch text NOT NULL,
    aliases text[] NOT NULL DEFAULT '{}',
    implies text[] NOT NULL DEFAULT '{}',
    definition text NOT NULL,
    facet_value_id uuid UNIQUE REFERENCES gallery_facet_values(id) ON DELETE RESTRICT,
    person boolean NOT NULL,
    enabled boolean NOT NULL DEFAULT true,
    display_group text NOT NULL,
    tier smallint NOT NULL CHECK (tier BETWEEN 1 AND 3),
    ordinal integer NOT NULL,
    vocabulary_version text NOT NULL
);

-- Each revision is an immutable snapshot, including the source observations.
-- A withdrawn batch appends a revision instead of erasing audit evidence.
CREATE TABLE gallery_annotation_history (
    image_id uuid NOT NULL REFERENCES gallery_images(id) ON DELETE CASCADE,
    asset_id uuid NOT NULL,
    revision bigint NOT NULL CHECK (revision > 0),
    batch_id text NOT NULL,
    operation text NOT NULL CHECK (operation IN ('import','edit','withdraw')),
    operator_id text NOT NULL,
    preview_sha256 text NOT NULL CHECK (preview_sha256 = '' OR preview_sha256 ~ '^[a-f0-9]{64}$'),
    source text NOT NULL,
    vocabulary_version text NOT NULL,
    status text NOT NULL CHECK (status IN ('unmarked','review','marked','edited')),
    document jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (image_id, revision)
);
CREATE INDEX gallery_annotation_batch_idx ON gallery_annotation_history(batch_id, operation, image_id);
CREATE UNIQUE INDEX gallery_annotation_import_uidx ON gallery_annotation_history(batch_id,image_id) WHERE operation='import';

CREATE TABLE gallery_image_annotations (
    image_id uuid PRIMARY KEY,
    revision bigint NOT NULL,
    FOREIGN KEY (image_id,revision) REFERENCES gallery_annotation_history(image_id,revision) ON DELETE CASCADE
);

CREATE VIEW gallery_current_annotations AS
SELECT h.* FROM gallery_image_annotations a
JOIN gallery_annotation_history h USING (image_id,revision)
JOIN gallery_images i ON i.id=h.image_id AND i.asset_id=h.asset_id;

-- Slot zero holds observations of the scene. Positive slots belong to one person.
CREATE TABLE gallery_annotation_links (
    image_id uuid NOT NULL REFERENCES gallery_image_annotations(image_id) ON DELETE CASCADE,
    slot smallint NOT NULL CHECK (slot BETWEEN 0 AND 32),
    position text NOT NULL,
    term_key text NOT NULL REFERENCES gallery_annotation_terms(key) ON DELETE RESTRICT,
    inferred boolean NOT NULL,
    PRIMARY KEY (image_id,slot,term_key)
);
CREATE INDEX gallery_annotation_term_idx ON gallery_annotation_links(term_key,image_id,slot);

-- A mapped leaf has one search identity for both ordinary and full assignments.
CREATE VIEW gallery_feature_leaves AS
WITH RECURSIVE tree AS (
    SELECT v.id,v.slug,v.name,v.parent_id,v.editorial_position
    FROM gallery_facet_values v JOIN gallery_facets f ON f.id=v.facet_id
    WHERE f.slug='image-features' AND f.status='active' AND v.status='active' AND v.parent_id IS NULL
    UNION ALL
    SELECT c.id,c.slug,c.name,c.parent_id,c.editorial_position FROM gallery_facet_values c
    JOIN tree p ON p.id=c.parent_id WHERE c.status='active'
)
SELECT v.id,v.slug,v.name,p.name AS branch,v.editorial_position FROM tree v JOIN tree p ON p.id=v.parent_id
WHERE NOT EXISTS (SELECT 1 FROM gallery_facet_values c WHERE c.parent_id=v.id);

CREATE VIEW gallery_feature_terms AS
SELECT COALESCE(v.slug,t.key) AS key,COALESCE(v.name,t.name) AS name, t.aliases, t.display_group,
       t.person,t.tier,t.ordinal,t.key AS term_key,t.facet_value_id
FROM gallery_annotation_terms t LEFT JOIN gallery_feature_leaves v ON v.id=t.facet_value_id
WHERE t.enabled AND (t.facet_value_id IS NULL OR v.id IS NOT NULL)
UNION ALL
SELECT v.slug,v.name,ARRAY[]::text[],v.branch,false,3,v.editorial_position,NULL,v.id
FROM gallery_feature_leaves v
WHERE NOT EXISTS (SELECT 1 FROM gallery_annotation_terms t WHERE t.facet_value_id=v.id);

CREATE VIEW gallery_feature_facts AS
SELECT l.image_id,l.slot,l.position,t.key AS term_key,l.inferred
FROM gallery_annotation_links l
JOIN gallery_current_annotations a ON a.image_id=l.image_id
JOIN gallery_feature_terms t ON t.term_key=l.term_key
UNION ALL
SELECT m.image_id,0::smallint,'',t.key,false
FROM gallery_image_facet_assignments m JOIN gallery_feature_terms t ON t.facet_value_id=m.facet_value_id;

-- The extra submission choices follow the existing leaf-only assignment policy.
CREATE TABLE gallery_annotation_setup (
    seed text PRIMARY KEY
);

CREATE FUNCTION gallery_seed_annotation_choices() RETURNS void LANGUAGE plpgsql AS $$
DECLARE catalog uuid; features uuid; item record; parent uuid; changed boolean := false;
BEGIN
    SELECT f.catalog_id,f.id INTO catalog,features FROM gallery_facets f JOIN gallery_classification_catalogs c ON c.id=f.catalog_id
    WHERE f.slug='image-features' AND c.catalog_key='gallery';
    IF features IS NULL THEN RETURN; END IF;
    INSERT INTO gallery_annotation_setup(seed) VALUES ('common-choices') ON CONFLICT DO NOTHING;
    IF NOT FOUND THEN RETURN; END IF;
    FOR item IN SELECT * FROM (VALUES
        ('sleeve-length','袖长','clothing',3),
        ('scene-items','物件','environment',3),
        ('ylf-0302','闭眼','expression',20),
        ('ylf-0303','单眼闭合','expression',21),
        ('ylf-0581','色块或图形背景','background-type',20),
        ('ylf-0580','可辨场景','background-type',21),
        ('ylf-0129','粉色内层发','hair-color',20),
        ('ylf-0159','猫耳','character-traits',20),
        ('ylf-0235','长袖','sleeve-length',1),
        ('ylf-0236','短袖','sleeve-length',2),
        ('ylf-0241','无袖','sleeve-length',3),
        ('ylf-0265','太阳镜','accessories',20),
        ('ylf-0256','蝴蝶结发饰','accessories',21),
        ('ylf-0362','心形手势','pose',20),
        ('ylf-0368','手托脸','pose',21),
        ('ylf-0489','新年','scene',20),
        ('ylf-0491','圣诞节','scene',21),
        ('ylf-0495','伞','scene-items',1),
        ('ylf-0501','枕头','scene-items',2),
        ('ylf-0516','玩偶','scene-items',3),
        ('ylf-0594','逆光','color-treatment',20),
        ('ylf-0606','蓝色调','color-treatment',21),
        ('ylf-0610','黑白配色','color-treatment',22),
        ('ylf-0626','可见文字','image-form',20),
        ('ylf-0635','心形符号','image-form',21)
    ) AS seed(slug,name,parent_slug,rank) LOOP
        IF EXISTS (SELECT 1 FROM gallery_facet_values WHERE facet_id=features AND slug=item.slug) THEN CONTINUE; END IF;
        SELECT id INTO parent FROM gallery_facet_values WHERE facet_id=features AND slug=item.parent_slug;
        IF parent IS NULL OR EXISTS (SELECT 1 FROM gallery_facet_values WHERE facet_id=features AND name=item.name) THEN
            RAISE EXCEPTION 'check image feature mapping for %',item.slug;
        END IF;
        INSERT INTO gallery_facet_values(id,catalog_id,facet_id,parent_id,slug,name,status,editorial_position,first_activated_at)
        VALUES (uuidv7(),catalog,features,parent,item.slug,item.name,'active',item.rank,now());
        changed := true;
    END LOOP;
    IF changed THEN UPDATE gallery_classification_catalogs SET revision=revision+1,updated_at=now() WHERE id=catalog; END IF;
END $$;

SELECT gallery_seed_annotation_choices();
