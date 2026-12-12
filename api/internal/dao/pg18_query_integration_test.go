package dao_test

import (
	"context"
	"reflect"
	"sync"
	"testing"

	"github.com/yueli-official/foundation/go/classification"
	"github.com/yueli-official/gallery/api/internal/model"
)

func TestPostgreSQL18ContextualCategoryCountsPreserveOtherFacetsAndCountDistinctImages(t *testing.T) {
	fixture := newGalleryPG18Fixture(t)
	if _, err := fixture.SQL.Exec(`
INSERT INTO gallery_classification_catalogs (id, catalog_key) VALUES ('01990000-0000-7000-8000-000000000001', 'gallery');
INSERT INTO gallery_categories (id, catalog_id, parent_id, slug, name, status, first_activated_at) VALUES
('01990000-0000-7000-8100-000000000001', '01990000-0000-7000-8000-000000000001', NULL, 'visual', '视觉', 'active', NOW()),
('01990000-0000-7000-8100-000000000002', '01990000-0000-7000-8000-000000000001', '01990000-0000-7000-8100-000000000001', 'wallpaper', '壁纸', 'active', NOW()),
('01990000-0000-7000-8100-000000000003', '01990000-0000-7000-8000-000000000001', NULL, 'illustration', '插画', 'active', NOW());
INSERT INTO gallery_facets (id, catalog_id, slug, name, status, first_activated_at)
VALUES ('01990000-0000-7000-8200-000000000001', '01990000-0000-7000-8000-000000000001', 'scene', '场景', 'active', NOW());
INSERT INTO gallery_facet_values (id, catalog_id, facet_id, slug, name, status, first_activated_at) VALUES
('01990000-0000-7000-8300-000000000001', '01990000-0000-7000-8000-000000000001', '01990000-0000-7000-8200-000000000001', 'nature', '自然', 'active', NOW()),
('01990000-0000-7000-8300-000000000002', '01990000-0000-7000-8000-000000000001', '01990000-0000-7000-8200-000000000001', 'people', '人物', 'active', NOW());
INSERT INTO gallery_images (id, public_id, asset_id, title, alt_text, width, height, processing_state, review_state, publication_state, safety_state, public_rendition_ready, published_at) VALUES
('01990000-0000-7000-8400-000000000001', 'M8x5aBB1', '01990000-0000-7000-8500-000000000001', '自然壁纸', '自然壁纸', 1600, 900, 'ready', 'approved', 'published', 'safe', TRUE, NOW()),
('01990000-0000-7000-8400-000000000002', 'M8x5aBB2', '01990000-0000-7000-8500-000000000002', '人物壁纸', '人物壁纸', 1600, 900, 'ready', 'approved', 'published', 'safe', TRUE, NOW()),
('01990000-0000-7000-8400-000000000003', 'M8x5aBB3', '01990000-0000-7000-8500-000000000003', '自然插画', '自然插画', 1600, 900, 'ready', 'approved', 'published', 'safe', TRUE, NOW()),
('01990000-0000-7000-8400-000000000004', 'M8x5aBB4', '01990000-0000-7000-8500-000000000004', '隐藏插画', '隐藏插画', 1600, 900, 'ready', 'approved', 'hidden', 'safe', TRUE, NULL);
INSERT INTO gallery_image_category_assignments (image_id, category_id) VALUES
('01990000-0000-7000-8400-000000000001', '01990000-0000-7000-8100-000000000001'),
('01990000-0000-7000-8400-000000000001', '01990000-0000-7000-8100-000000000002'),
('01990000-0000-7000-8400-000000000002', '01990000-0000-7000-8100-000000000002'),
('01990000-0000-7000-8400-000000000003', '01990000-0000-7000-8100-000000000003'),
('01990000-0000-7000-8400-000000000004', '01990000-0000-7000-8100-000000000003');
INSERT INTO gallery_image_facet_assignments (image_id, facet_value_id) VALUES
('01990000-0000-7000-8400-000000000001', '01990000-0000-7000-8300-000000000001'),
('01990000-0000-7000-8400-000000000002', '01990000-0000-7000-8300-000000000002'),
('01990000-0000-7000-8400-000000000003', '01990000-0000-7000-8300-000000000001'),
('01990000-0000-7000-8400-000000000004', '01990000-0000-7000-8300-000000000001');`); err != nil {
		t.Fatal(err)
	}

	groups, freshness, err := fixture.Store.ClassificationCandidateCounts(context.Background(), model.ImageQuery{}, []classification.CandidateCountGroupRequest{{
		Kind: classification.FilterGroupCategory,
		OtherFilters: classification.FilterPlan{Groups: []classification.FilterGroup{{
			Kind: classification.FilterGroupFacet, OwnerID: "01990000-0000-7000-8200-000000000001",
			ValueIDs: []string{"01990000-0000-7000-8300-000000000001"},
		}}},
		Candidates: []classification.CandidateBucketRequest{
			{ValueID: "01990000-0000-7000-8100-000000000001", MatchingIDs: []string{"01990000-0000-7000-8100-000000000001", "01990000-0000-7000-8100-000000000002"}},
			{ValueID: "01990000-0000-7000-8100-000000000003", MatchingIDs: []string{"01990000-0000-7000-8100-000000000003"}},
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	want := []classification.CandidateCountGroup{{
		Kind: classification.FilterGroupCategory,
		Counts: []classification.CandidateCount{
			{ValueID: "01990000-0000-7000-8100-000000000001", Count: 1},
			{ValueID: "01990000-0000-7000-8100-000000000003", Count: 1},
		},
	}}
	if freshness == "" || !reflect.DeepEqual(groups, want) {
		t.Fatalf("groups = %#v, freshness = %q", groups, freshness)
	}
}

func TestPostgreSQL18RelatedImagesRanksAndExplainsSharedSignals(t *testing.T) {
	fixture := newGalleryPG18Fixture(t)
	if _, err := fixture.SQL.Exec(`
INSERT INTO gallery_classification_catalogs (id, catalog_key) VALUES ('01990000-0000-7000-8000-000000000001', 'gallery');
INSERT INTO gallery_categories (id, catalog_id, slug, name, status, first_activated_at) VALUES
('01990000-0000-7000-8100-000000000001', '01990000-0000-7000-8000-000000000001', 'wallpaper', '壁纸', 'active', NOW()),
('01990000-0000-7000-8100-000000000002', '01990000-0000-7000-8000-000000000001', 'illustration', '插画', 'active', NOW());
INSERT INTO gallery_facets (id, catalog_id, slug, name, status, first_activated_at)
VALUES ('01990000-0000-7000-8200-000000000001', '01990000-0000-7000-8000-000000000001', 'scene', '场景', 'active', NOW());
INSERT INTO gallery_facet_values (id, catalog_id, facet_id, slug, name, status, first_activated_at)
VALUES ('01990000-0000-7000-8300-000000000001', '01990000-0000-7000-8000-000000000001', '01990000-0000-7000-8200-000000000001', 'nature', '自然', 'active', NOW());
INSERT INTO gallery_images (id, public_id, asset_id, title, alt_text, width, height, processing_state, review_state, publication_state, safety_state, public_rendition_ready, published_at) VALUES
('01990000-0000-7000-8400-000000000001', 'M8x5aBB5', '01990000-0000-7000-8500-000000000001', '来源图片', '来源图片', 1600, 900, 'ready', 'approved', 'published', 'safe', TRUE, NOW()),
('01990000-0000-7000-8400-000000000002', 'M8x5aBB6', '01990000-0000-7000-8500-000000000002', '同类图片', '同类图片', 1600, 900, 'ready', 'approved', 'published', 'safe', TRUE, NOW()),
('01990000-0000-7000-8400-000000000003', 'M8x5aBB7', '01990000-0000-7000-8500-000000000003', '同属性图片', '同属性图片', 1600, 900, 'ready', 'approved', 'published', 'safe', TRUE, NOW()),
('01990000-0000-7000-8400-000000000004', 'M8x5aBB8', '01990000-0000-7000-8500-000000000004', '隐藏图片', '隐藏图片', 1600, 900, 'ready', 'approved', 'hidden', 'safe', TRUE, NULL);
INSERT INTO gallery_image_category_assignments (image_id, category_id) VALUES
('01990000-0000-7000-8400-000000000001', '01990000-0000-7000-8100-000000000001'),
('01990000-0000-7000-8400-000000000002', '01990000-0000-7000-8100-000000000001'),
('01990000-0000-7000-8400-000000000003', '01990000-0000-7000-8100-000000000002'),
('01990000-0000-7000-8400-000000000004', '01990000-0000-7000-8100-000000000001');
INSERT INTO gallery_image_primary_categories (image_id, category_id) VALUES
('01990000-0000-7000-8400-000000000001', '01990000-0000-7000-8100-000000000001'),
('01990000-0000-7000-8400-000000000002', '01990000-0000-7000-8100-000000000001'),
('01990000-0000-7000-8400-000000000003', '01990000-0000-7000-8100-000000000002'),
('01990000-0000-7000-8400-000000000004', '01990000-0000-7000-8100-000000000001');
INSERT INTO gallery_image_facet_assignments (image_id, facet_value_id) VALUES
('01990000-0000-7000-8400-000000000001', '01990000-0000-7000-8300-000000000001'),
('01990000-0000-7000-8400-000000000003', '01990000-0000-7000-8300-000000000001');`); err != nil {
		t.Fatal(err)
	}

	values, err := fixture.Store.RelatedImages(context.Background(), "01990000-0000-7000-8400-000000000001", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(values) != 2 || values[0].ID != "01990000-0000-7000-8400-000000000002" || values[1].ID != "01990000-0000-7000-8400-000000000003" {
		t.Fatalf("unexpected related ranking: %#v", values)
	}
	if len(values[0].Reasons) == 0 || values[0].Reasons[0].Kind != "primary_category" {
		t.Fatalf("same primary category must be explained: %#v", values[0].Reasons)
	}
	if len(values[1].Reasons) == 0 || values[1].Reasons[0].Kind != "facet" {
		t.Fatalf("shared facet must be explained: %#v", values[1].Reasons)
	}
}

func TestPostgreSQL18TagKeysetCursorBreaksCaseInsensitiveNameTiesWithoutGaps(t *testing.T) {
	fixture := newGalleryPG18Fixture(t)
	if _, err := fixture.SQL.Exec(`
INSERT INTO gallery_classification_catalogs (id, catalog_key) VALUES ('01990000-0000-7000-8000-000000000001', 'gallery');
INSERT INTO gallery_tags (id, catalog_id, current_name, current_slug) VALUES
('01990000-0000-7000-8600-000000000001', '01990000-0000-7000-8000-000000000001', 'Alpha', 'alpha-upper'),
('01990000-0000-7000-8600-000000000002', '01990000-0000-7000-8000-000000000001', 'alpha', 'alpha-lower'),
('01990000-0000-7000-8600-000000000003', '01990000-0000-7000-8000-000000000001', 'Beta', 'beta'),
('01990000-0000-7000-8600-000000000004', '01990000-0000-7000-8000-000000000001', 'Gamma', 'gamma');`); err != nil {
		t.Fatal(err)
	}

	first, hasMore, err := fixture.Store.ClassificationTags(context.Background(), model.ClassificationTagCursor{}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if !hasMore || len(first) != 2 || first[0].ID != "01990000-0000-7000-8600-000000000001" || first[1].ID != "01990000-0000-7000-8600-000000000002" {
		t.Fatalf("first page = %#v, hasMore = %v", first, hasMore)
	}
	second, hasMore, err := fixture.Store.ClassificationTags(context.Background(), model.ClassificationTagCursor{
		Name: first[1].Name,
		ID:   first[1].ID,
	}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if hasMore || len(second) != 2 || second[0].ID != "01990000-0000-7000-8600-000000000003" || second[1].ID != "01990000-0000-7000-8600-000000000004" {
		t.Fatalf("second page = %#v, hasMore = %v", second, hasMore)
	}
}

func TestPostgreSQL18TagLookupReturnsCanonicalAndMissingInputsInRequestOrder(t *testing.T) {
	fixture := newGalleryPG18Fixture(t)
	if _, err := fixture.SQL.Exec(`
INSERT INTO gallery_classification_catalogs (id, catalog_key) VALUES ('01990000-0000-7000-8000-000000000001', 'gallery');
INSERT INTO gallery_tags (id, catalog_id, current_name, current_slug)
VALUES ('01990000-0000-7000-8600-000000000001', '01990000-0000-7000-8000-000000000001', 'Alpha', 'alpha');
INSERT INTO gallery_tag_lookup_entries (catalog_id, lookup_key, target_tag_id, kind, display_value)
VALUES ('01990000-0000-7000-8000-000000000001', 'alpha', '01990000-0000-7000-8600-000000000001', 'canonical', 'Alpha');`); err != nil {
		t.Fatal(err)
	}

	matches, freshness, err := fixture.Store.ClassificationTagMatches(context.Background(), []classification.TagLookupRequest{
		{LookupKey: "alpha", DisplayValue: "Alpha"},
		{LookupKey: "missing", DisplayValue: "Missing"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []classification.TagMatch{
		{LookupKey: "alpha", Kind: classification.TagMatchCanonical, TagID: "01990000-0000-7000-8600-000000000001"},
		{LookupKey: "missing", Kind: classification.TagMatchNotFound},
	}
	if freshness == "" || !reflect.DeepEqual(matches, want) {
		t.Fatalf("matches = %#v, freshness = %q", matches, freshness)
	}
}

func TestPostgreSQL18CollectableAcceptsMultipleImageIDsAsOneArrayParameter(t *testing.T) {
	fixture := newGalleryPG18Fixture(t)
	if _, err := fixture.SQL.Exec(`
INSERT INTO gallery_images (id, public_id, asset_id, title, alt_text, width, height, processing_state, review_state, publication_state, safety_state, public_rendition_ready, published_at) VALUES
('01990000-0000-7000-8400-000000000001', 'M8x5aB15', '01990000-0000-7000-8500-000000000001', '公开一', '公开一', 1600, 900, 'ready', 'approved', 'published', 'safe', TRUE, NOW()),
('01990000-0000-7000-8400-000000000002', 'M8x5aB16', '01990000-0000-7000-8500-000000000002', '公开二', '公开二', 1600, 900, 'ready', 'approved', 'published', 'safe', TRUE, NOW()),
('01990000-0000-7000-8400-000000000003', 'M8x5aB17', '01990000-0000-7000-8500-000000000003', '隐藏', '隐藏', 1600, 900, 'ready', 'approved', 'hidden', 'safe', TRUE, NULL);`); err != nil {
		t.Fatal(err)
	}

	got, err := fixture.Store.Collectable(context.Background(), []string{
		"01990000-0000-7000-8400-000000000001",
		"01990000-0000-7000-8400-000000000002",
		"01990000-0000-7000-8400-000000000003",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{
		"01990000-0000-7000-8400-000000000001": true,
		"01990000-0000-7000-8400-000000000002": true,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("collectable = %#v, want %#v", got, want)
	}
}

func TestPostgreSQL18EventsAggregateDailyAndRankingSnapshotsRefreshOnce(t *testing.T) {
	fixture := newGalleryPG18Fixture(t)
	if _, err := fixture.SQL.Exec(`
INSERT INTO gallery_images (id, public_id, asset_id, title, alt_text, width, height, processing_state, review_state, publication_state, safety_state, public_rendition_ready, published_at) VALUES
('01990000-0000-7000-8400-000000000001', 'M8x5aB18', '01990000-0000-7000-8500-000000000001', '第一张', '第一张', 1600, 900, 'ready', 'approved', 'published', 'safe', TRUE, NOW() - INTERVAL '1 hour'),
('01990000-0000-7000-8400-000000000002', 'M8x5aB19', '01990000-0000-7000-8500-000000000002', '第二张', '第二张', 1600, 900, 'ready', 'approved', 'published', 'safe', TRUE, NOW());`); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	subject := model.Subject{Kind: "guest", ID: "guest-1"}
	for _, event := range []model.EventInput{
		{Type: "qualified_view", SessionKey: "session-1"},
		{Type: "qualified_view", SessionKey: "session-1"},
		{Type: "favorite"},
		{Type: "unfavorite"},
		{Type: "share"},
	} {
		if err := fixture.Store.RecordEvent(ctx, subject, "01990000-0000-7000-8400-000000000001", event); err != nil {
			t.Fatal(err)
		}
	}
	var views, visitors, favorites, shares int64
	if err := fixture.SQL.QueryRow(`
SELECT qualified_views, unique_visitors, favorites, shares
FROM gallery_image_metrics_daily
WHERE image_id = '01990000-0000-7000-8400-000000000001'
ORDER BY metric_date DESC LIMIT 1`).Scan(&views, &visitors, &favorites, &shares); err != nil {
		t.Fatal(err)
	}
	if views != 2 || visitors != 1 || favorites != 0 || shares != 1 {
		t.Fatalf("aggregated metrics = views %d visitors %d favorites %d shares %d", views, visitors, favorites, shares)
	}

	if _, err := fixture.SQL.Exec(`DELETE FROM gallery_ranking_snapshots`); err != nil {
		t.Fatal(err)
	}
	var wait sync.WaitGroup
	errorsSeen := make(chan error, 8)
	for range 8 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			_, rankingErr := fixture.Store.Ranking(ctx, "trending", "7d", 60)
			errorsSeen <- rankingErr
		}()
	}
	wait.Wait()
	close(errorsSeen)
	for rankingErr := range errorsSeen {
		if rankingErr != nil {
			t.Fatal(rankingErr)
		}
	}
	var snapshotCount int
	if err := fixture.SQL.QueryRow(`SELECT COUNT(*) FROM gallery_ranking_snapshots`).Scan(&snapshotCount); err != nil {
		t.Fatal(err)
	}
	if snapshotCount != 1 {
		t.Fatalf("concurrent cache miss created %d snapshots, want 1", snapshotCount)
	}
	first, err := fixture.Store.Ranking(ctx, "trending", "7d", 60)
	if err != nil {
		t.Fatal(err)
	}
	if first.Generated == nil || len(first.Images) != 2 || first.Images[0].ID != "01990000-0000-7000-8400-000000000001" {
		t.Fatalf("first ranking = %#v", first)
	}
	if _, err := fixture.SQL.Exec(`
INSERT INTO gallery_image_metrics_daily (image_id, metric_date, qualified_views)
VALUES ('01990000-0000-7000-8400-000000000002', CURRENT_DATE, 100)
ON CONFLICT (image_id, metric_date) DO UPDATE SET qualified_views = 100`); err != nil {
		t.Fatal(err)
	}
	cached, err := fixture.Store.Ranking(ctx, "trending", "7d", 60)
	if err != nil {
		t.Fatal(err)
	}
	if cached.Images[0].ID != first.Images[0].ID || !cached.Generated.Equal(first.Generated) {
		t.Fatalf("fresh snapshot was not reused: first %#v cached %#v", first, cached)
	}
	if _, err := fixture.SQL.Exec(`UPDATE gallery_ranking_snapshots SET expires_at = NOW() - INTERVAL '1 second'`); err != nil {
		t.Fatal(err)
	}
	refreshed, err := fixture.Store.Ranking(ctx, "trending", "7d", 60)
	if err != nil {
		t.Fatal(err)
	}
	if len(refreshed.Images) != 2 || refreshed.Images[0].ID != "01990000-0000-7000-8400-000000000002" {
		t.Fatalf("expired snapshot did not refresh: %#v", refreshed)
	}
	if _, err := fixture.SQL.Exec(`UPDATE gallery_images SET publication_state = 'hidden', published_at = NULL WHERE id = '01990000-0000-7000-8400-000000000002'`); err != nil {
		t.Fatal(err)
	}
	withoutHidden, err := fixture.Store.Ranking(ctx, "trending", "7d", 60)
	if err != nil {
		t.Fatal(err)
	}
	if len(withoutHidden.Images) != 1 || withoutHidden.Images[0].ID != "01990000-0000-7000-8400-000000000001" {
		t.Fatalf("cached snapshot exposed an ineligible image: %#v", withoutHidden)
	}
	if _, err := fixture.SQL.Exec(`
UPDATE gallery_images SET publication_state = 'published', published_at = NOW() WHERE id = '01990000-0000-7000-8400-000000000002';
UPDATE gallery_ranking_snapshots SET expires_at = NOW() - INTERVAL '1 second';
CREATE FUNCTION reject_gallery_snapshot_refresh() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'simulated snapshot writer outage';
END $$;
CREATE TRIGGER reject_gallery_snapshot_refresh
BEFORE INSERT ON gallery_ranking_snapshots
FOR EACH STATEMENT EXECUTE FUNCTION reject_gallery_snapshot_refresh();`); err != nil {
		t.Fatal(err)
	}
	fallback, err := fixture.Store.Ranking(ctx, "trending", "7d", 60)
	if err != nil {
		t.Fatal(err)
	}
	if fallback.Generated == nil || !fallback.Generated.Equal(refreshed.Generated) || len(fallback.Images) != 2 || fallback.Images[0].ID != "01990000-0000-7000-8400-000000000002" {
		t.Fatalf("ranking did not degrade to the latest expired snapshot: %#v", fallback)
	}
}
