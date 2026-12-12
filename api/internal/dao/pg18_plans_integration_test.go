package dao_test

import (
	"database/sql"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/lib/pq"
)

func TestPostgreSQL18TagKeysetPlanUsesCursorIndexAtScale(t *testing.T) {
	fixture := newGalleryPG18Fixture(t)
	if _, err := fixture.SQL.Exec(`INSERT INTO gallery_classification_catalogs (id, catalog_key) VALUES ('01990000-0000-7000-8000-000000000001', 'gallery')`); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.SQL.Exec(`
INSERT INTO gallery_tags (id, catalog_id, current_name, current_slug)
SELECT seed.id, '01990000-0000-7000-8000-000000000001',
       'Tag ' || LPAD(seed.ordinality::text, 5, '0'),
       'tag-' || LPAD(seed.ordinality::text, 5, '0')
FROM unnest($1::uuid[]) WITH ORDINALITY AS seed(id, ordinality)`, pq.Array(fixtureIdentifiers("tag-plan", 20000))); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.SQL.Exec(`ANALYZE gallery_tags`); err != nil {
		t.Fatal(err)
	}
	var cursorID string
	if err := fixture.SQL.QueryRow(`SELECT id::text FROM gallery_tags WHERE current_slug = 'tag-10000'`).Scan(&cursorID); err != nil {
		t.Fatal(err)
	}
	rows, err := fixture.SQL.Query(`
EXPLAIN (ANALYZE, BUFFERS, FORMAT TEXT)
SELECT tag.id::text AS id, tag.current_name AS name, tag.current_slug AS slug, tag.status,
       COALESCE(tag.replacement_id::text, '') AS replacement_id,
       ((SELECT COUNT(*) FROM gallery_submission_tag_assignments assignment WHERE assignment.tag_id = tag.id) +
        (SELECT COUNT(*) FROM gallery_image_tag_assignments assignment WHERE assignment.tag_id = tag.id))::bigint AS assignment_count,
       (SELECT COUNT(*) FROM gallery_tag_lookup_entries entry WHERE entry.target_tag_id = tag.id AND entry.kind = 'alias')::bigint AS alias_count
FROM gallery_tags tag
WHERE (LOWER(tag.current_name), tag.id) > (LOWER($1), $2::uuid)
ORDER BY LOWER(tag.current_name), tag.id
LIMIT 41`, "Tag 10000", cursorID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var lines []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		lines = append(lines, line)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	plan := strings.Join(lines, "\n")
	t.Logf("Tag keyset EXPLAIN baseline:\n%s", plan)
	if !strings.Contains(plan, "gallery_tags_name_cursor_idx") {
		t.Fatalf("Tag keyset plan is not cursor-index backed:\n%s", plan)
	}
}

func TestPostgreSQL18ContextualCountPlanUsesAssignmentIndexesAtScale(t *testing.T) {
	fixture := newGalleryPG18Fixture(t)
	tx, err := fixture.SQL.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`
INSERT INTO gallery_classification_catalogs (id, catalog_key) VALUES ('01990000-0000-7000-8000-000000000001', 'gallery');
CREATE TEMP TABLE seed_categories (ordinal integer PRIMARY KEY, id uuid NOT NULL) ON COMMIT DROP;`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`
INSERT INTO seed_categories
SELECT ordinality::integer, id FROM unnest($1::uuid[]) WITH ORDINALITY AS seed(id, ordinality)`,
		pq.Array(fixtureIdentifiers("context-category", 100))); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`
INSERT INTO gallery_categories (id, catalog_id, slug, name, status, first_activated_at)
SELECT id, '01990000-0000-7000-8000-000000000001', 'category-' || ordinal, '分类 ' || ordinal, 'active', NOW()
FROM seed_categories;
INSERT INTO gallery_facets (id, catalog_id, slug, name, status, first_activated_at)
VALUES ('01990000-0000-7000-8200-000000000001', '01990000-0000-7000-8000-000000000001', 'scene', '场景', 'active', NOW());
CREATE TEMP TABLE seed_facet_values (ordinal integer PRIMARY KEY, id uuid NOT NULL) ON COMMIT DROP;`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`
INSERT INTO seed_facet_values
SELECT ordinality::integer, id FROM unnest($1::uuid[]) WITH ORDINALITY AS seed(id, ordinality)`,
		pq.Array(fixtureIdentifiers("context-facet-value", 10))); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`
INSERT INTO gallery_facet_values (id, catalog_id, facet_id, slug, name, status, first_activated_at)
SELECT id, '01990000-0000-7000-8000-000000000001', '01990000-0000-7000-8200-000000000001',
       'scene-' || ordinal, '场景 ' || ordinal, 'active', NOW()
FROM seed_facet_values;
CREATE TEMP TABLE seed_images (ordinal integer PRIMARY KEY, id uuid NOT NULL, asset_id uuid NOT NULL) ON COMMIT DROP;`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`
INSERT INTO seed_images
SELECT ordinality::integer, id, asset_id
FROM unnest($1::uuid[], $2::uuid[]) WITH ORDINALITY AS seed(id, asset_id, ordinality)`,
		pq.Array(fixtureIdentifiers("context-image", 12000)),
		pq.Array(fixtureIdentifiers("context-asset", 12000))); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`
INSERT INTO gallery_images (id, public_id, asset_id, title, alt_text, width, height, processing_state, review_state, publication_state, safety_state, public_rendition_ready, published_at)
SELECT id, translate(lpad(ordinal::text, 8, '0'), '0', 'A'), asset_id, '图片 ' || ordinal, '图片 ' || ordinal, 1600, 900, 'ready', 'approved', 'published', 'safe', TRUE,
       NOW() - ordinal * INTERVAL '1 second'
FROM seed_images;
INSERT INTO gallery_image_category_assignments (image_id, category_id)
SELECT image.id, category.id
FROM seed_images image
JOIN seed_categories category ON category.ordinal = ((image.ordinal - 1) % 100) + 1;
INSERT INTO gallery_image_facet_assignments (image_id, facet_value_id)
SELECT image.id, value.id
FROM seed_images image
JOIN seed_facet_values value ON value.ordinal = ((image.ordinal - 1) % 10) + 1;
ANALYZE gallery_images;
ANALYZE gallery_image_category_assignments;
ANALYZE gallery_image_facet_assignments;`); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	categoryOne := fixtureIdentifier("context-category", 1)
	categoryTwo := fixtureIdentifier("context-category", 2)
	facetValue := fixtureIdentifier("context-facet-value", 1)
	payload := fmt.Sprintf(`[{"value_id":%q,"matching_ids":[%q]},{"value_id":%q,"matching_ids":[%q]}]`, categoryOne, categoryOne, categoryTwo, categoryTwo)
	rows, err := fixture.SQL.Query(`
EXPLAIN (ANALYZE, BUFFERS, FORMAT TEXT)
WITH candidates AS (
    SELECT value_id::uuid AS value_id,
           ARRAY(SELECT item::uuid FROM jsonb_array_elements_text(matching_ids) AS elements(item))::uuid[] AS matching_ids
    FROM jsonb_to_recordset($1::jsonb) AS candidate(value_id text, matching_ids jsonb)
)
SELECT candidate.value_id::text AS value_id,
       (
           SELECT COUNT(DISTINCT i.id)::bigint
           FROM gallery_images i
           WHERE i.processing_state = 'ready'
             AND i.review_state IN ('not_required', 'approved')
             AND i.publication_state = 'published'
             AND i.safety_state = 'safe'
             AND i.public_rendition_ready
             AND EXISTS (
                 SELECT 1
                 FROM gallery_image_facet_assignments facet_assignment
                 JOIN gallery_facet_values facet_value ON facet_value.id = facet_assignment.facet_value_id
                 WHERE facet_assignment.image_id = i.id
                   AND facet_value.facet_id = $2::uuid
                   AND facet_assignment.facet_value_id = ANY($3::uuid[])
             )
             AND EXISTS (
                 SELECT 1
                 FROM gallery_image_category_assignments assignment
                 WHERE assignment.image_id = i.id
                   AND assignment.category_id = ANY(candidate.matching_ids)
             )
       ) AS object_count
FROM candidates candidate
ORDER BY candidate.value_id`, payload, "01990000-0000-7000-8200-000000000001", "{"+facetValue+"}")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var lines []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		lines = append(lines, line)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	plan := strings.Join(lines, "\n")
	t.Logf("Contextual count EXPLAIN baseline:\n%s", plan)
	if !strings.Contains(plan, "gallery_image_facet_filter_idx") {
		t.Fatalf("contextual count plan does not use the Facet reverse index:\n%s", plan)
	}
	if !strings.Contains(plan, "gallery_image_category_filter_idx") && !strings.Contains(plan, "gallery_image_category_assignments_pkey") {
		t.Fatalf("contextual count plan does not use an index-backed Category join:\n%s", plan)
	}
}

func TestPostgreSQL18CatalogScalePlansStayWithinBudgetAndOrderFromIndexes(t *testing.T) {
	fixture := newGalleryPG18Fixture(t)
	if _, err := fixture.SQL.Exec(`
INSERT INTO gallery_images (
    id, public_id, asset_id, title, description, alt_text, width, height,
    processing_state, review_state, publication_state, safety_state,
    public_rendition_ready, published_at, updated_at
)
SELECT seed.id, translate(lpad(seed.ordinality::text, 8, '0'), '0', 'A'), seed.asset_id,
       CASE WHEN seed.ordinality % 997 = 0 THEN 'Needle city ' || seed.ordinality ELSE 'Catalog image ' || seed.ordinality END,
       CASE WHEN seed.ordinality % 991 = 0 THEN 'rare needle description' ELSE 'curated visual' END,
       'Catalog image ' || seed.ordinality,
       1600, 900, 'ready', 'approved', 'published', 'safe', TRUE,
       NOW() - seed.ordinality * INTERVAL '1 second', NOW() - seed.ordinality * INTERVAL '1 second'
FROM unnest($1::uuid[], $2::uuid[]) WITH ORDINALITY AS seed(id, asset_id, ordinality)`,
		pq.Array(fixtureIdentifiers("catalog-image", 12000)),
		pq.Array(fixtureIdentifiers("catalog-asset", 12000))); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.SQL.Exec(`ANALYZE gallery_images`); err != nil {
		t.Fatal(err)
	}

	searchPlan := explainText(t, fixture.SQL, `
SELECT i.id
FROM gallery_images i
WHERE i.processing_state = 'ready'
  AND i.review_state IN ('not_required', 'approved')
  AND i.publication_state = 'published'
  AND i.safety_state = 'safe'
  AND i.public_rendition_ready
  AND (i.title ILIKE '%needle%' OR i.description ILIKE '%needle%')
ORDER BY i.published_at DESC, i.id DESC
LIMIT 40`)
	usesBothTrigramIndexes := strings.Contains(searchPlan, "gallery_images_public_title_search_idx") &&
		strings.Contains(searchPlan, "gallery_images_public_description_search_idx")
	if !usesBothTrigramIndexes && !strings.Contains(searchPlan, "Seq Scan on gallery_images") {
		t.Fatalf("public search uses neither the expected trigram indexes nor the measured small-catalog sequential baseline:\n%s", searchPlan)
	}
	// At 12k rows PostgreSQL may correctly prefer a ~300-buffer sequential scan
	// over two bitmap indexes. Keep that crossover explicit and tightly budgeted;
	// larger catalogs are expected to choose the trigram BitmapOr path.
	assertExecutionBudget(t, "public search", searchPlan, 100)

	titlePlan := explainText(t, fixture.SQL, `
SELECT i.id
FROM gallery_images i
WHERE i.processing_state = 'ready'
  AND i.review_state IN ('not_required', 'approved')
  AND i.publication_state = 'published'
  AND i.safety_state = 'safe'
  AND i.public_rendition_ready
ORDER BY LOWER(i.title), i.id
LIMIT 40`)
	if !strings.Contains(titlePlan, "gallery_images_public_title_idx") {
		t.Fatalf("public title sort is not index backed:\n%s", titlePlan)
	}
	assertExecutionBudget(t, "public title sort", titlePlan, 500)

	adminPlan := explainText(t, fixture.SQL, `
SELECT i.id
FROM gallery_images i
WHERE i.publication_state = 'published'
  AND i.processing_state = 'ready'
  AND i.review_state = 'approved'
  AND i.safety_state = 'safe'
ORDER BY i.updated_at DESC, i.id DESC
LIMIT 60`)
	if !strings.Contains(adminPlan, "gallery_images_admin_lifecycle_idx") {
		t.Fatalf("admin lifecycle query is not index backed:\n%s", adminPlan)
	}
	assertExecutionBudget(t, "admin lifecycle", adminPlan, 500)

	if _, err := fixture.SQL.Exec(`
INSERT INTO gallery_ranking_snapshots (id, ranking_kind, window_key, generated_at, expires_at)
VALUES ('01990000-0000-7000-8e00-000000000001', 'trending', '7d', NOW(), NOW() + INTERVAL '5 minutes');
INSERT INTO gallery_ranking_entries (snapshot_id, image_id, rank, score)
SELECT '01990000-0000-7000-8e00-000000000001', id,
       ROW_NUMBER() OVER (ORDER BY published_at DESC, id DESC),
       1
FROM gallery_images;
ANALYZE gallery_ranking_entries;`); err != nil {
		t.Fatal(err)
	}
	rankingPlan := explainText(t, fixture.SQL, `
SELECT image_id
FROM gallery_ranking_entries
WHERE snapshot_id = '01990000-0000-7000-8e00-000000000001'
ORDER BY rank
LIMIT 60`)
	if !strings.Contains(rankingPlan, "gallery_ranking_entries_snapshot_id_rank_key") {
		t.Fatalf("ranking cache read is not index backed:\n%s", rankingPlan)
	}
	assertExecutionBudget(t, "ranking snapshot", rankingPlan, 500)
}

func explainText(t *testing.T, db *sql.DB, query string) string {
	t.Helper()
	rows, err := db.Query("EXPLAIN (ANALYZE, BUFFERS, FORMAT TEXT) " + query)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var lines []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		lines = append(lines, line)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	plan := strings.Join(lines, "\n")
	t.Log(plan)
	return plan
}

var executionTimePattern = regexp.MustCompile(`Execution Time: ([0-9.]+) ms`)

func assertExecutionBudget(t *testing.T, name, plan string, milliseconds float64) {
	t.Helper()
	match := executionTimePattern.FindStringSubmatch(plan)
	if len(match) != 2 {
		t.Fatalf("%s plan has no execution timing:\n%s", name, plan)
	}
	value, err := strconv.ParseFloat(match[1], 64)
	if err != nil {
		t.Fatal(err)
	}
	if value > milliseconds {
		t.Fatalf("%s execution %.3fms exceeds %.0fms budget:\n%s", name, value, milliseconds, plan)
	}
}
