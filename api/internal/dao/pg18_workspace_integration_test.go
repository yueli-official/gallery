package dao_test

import (
	"context"
	"testing"
	"time"

	"github.com/yueli-official/gallery/api/internal/model"
)

func TestPostgreSQL18EditorialCollectionUpdateCoverAndManualOrder(t *testing.T) {
	fixture := newGalleryPG18Fixture(t)
	if _, err := fixture.SQL.Exec(`
INSERT INTO gallery_images (id, public_id, asset_id, title, alt_text, width, height, processing_state, review_state, publication_state, safety_state, public_rendition_ready, published_at) VALUES
('01990000-0000-7000-8400-000000000001', 'M8x5aBB9', '01990000-0000-7000-8500-000000000001', '第一张', '第一张', 1600, 900, 'ready', 'approved', 'published', 'safe', TRUE, NOW()),
('01990000-0000-7000-8400-000000000002', 'M8x5aB1B', '01990000-0000-7000-8500-000000000002', '第二张', '第二张', 1600, 900, 'ready', 'approved', 'published', 'safe', TRUE, NOW());
INSERT INTO gallery_collections (id, kind, resource_kind, owner_kind, owner_id, visibility, name, description)
VALUES ('01990000-0000-7000-8700-000000000001', 'gallery.editorial', 'gallery.image', 'site', 'gallery', 'private', '旧专题', '旧说明');
INSERT INTO gallery_collection_editorial (collection_id, slug)
VALUES ('01990000-0000-7000-8700-000000000001', 'old-slug');
INSERT INTO gallery_collection_members (collection_id, image_id, manual_position) VALUES
('01990000-0000-7000-8700-000000000001', '01990000-0000-7000-8400-000000000001', 1),
('01990000-0000-7000-8700-000000000001', '01990000-0000-7000-8400-000000000002', 0);`); err != nil {
		t.Fatal(err)
	}

	updated, err := fixture.Store.UpdateEditorialCollection(context.Background(), "01990000-0000-7000-8700-000000000001", model.EditorialCollectionUpdateInput{
		Version: 1, Name: "夜色", Description: "蓝调影像", Slug: "night-colors", Visibility: "public",
		CoverImageID: "01990000-0000-7000-8400-000000000002", SEOTitle: "夜色专题", SEODescription: "夜色图片精选",
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Version != 2 || updated.CoverImageID != "01990000-0000-7000-8400-000000000002" || updated.SEOTitle != "夜色专题" {
		t.Fatalf("unexpected updated collection: %#v", updated)
	}
	reordered, err := fixture.Store.ReorderEditorialMembers(context.Background(), updated.ID, updated.Version, []string{
		"01990000-0000-7000-8400-000000000001", "01990000-0000-7000-8400-000000000002",
	})
	if err != nil {
		t.Fatal(err)
	}
	if reordered.Version != 3 {
		t.Fatalf("reorder must bump version: %#v", reordered)
	}
	if _, err := fixture.Store.UpdateEditorialCollection(context.Background(), reordered.ID, model.EditorialCollectionUpdateInput{
		Version: 2, Name: "过期写入", Slug: "stale-write", Visibility: "public",
	}); err == nil {
		t.Fatal("stale expectedVersion must be rejected")
	}
	detail, err := fixture.Store.CollectionDetail(context.Background(), reordered.ID, 1, 12)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Images) != 2 || detail.Images[0].ID != "01990000-0000-7000-8400-000000000001" {
		t.Fatalf("manual order was not persisted: %#v", detail.Images)
	}
	if _, err := fixture.SQL.Exec(`
INSERT INTO gallery_images (id, public_id, asset_id, title, alt_text, width, height, processing_state, review_state, publication_state, safety_state, public_rendition_ready) VALUES
('01990000-0000-7000-8400-000000000003', 'M8x5aB11', '01990000-0000-7000-8500-000000000003', '隐藏成员', '隐藏成员', 1600, 900, 'ready', 'approved', 'hidden', 'safe', TRUE);
INSERT INTO gallery_collection_members (collection_id, image_id, manual_position)
VALUES ('01990000-0000-7000-8700-000000000001', '01990000-0000-7000-8400-000000000003', 2);`); err != nil {
		t.Fatal(err)
	}
	publicDetail, err := fixture.Store.PublicCollection(context.Background(), "night-colors", 1, 12)
	if err != nil {
		t.Fatal(err)
	}
	if publicDetail.ItemCount != 2 || len(publicDetail.Images) != 2 {
		t.Fatalf("hidden members must not affect the public collection: %#v", publicDetail)
	}
}

func TestPostgreSQL18PersonalWorkspaceFiltersAndPaginates(t *testing.T) {
	fixture := newGalleryPG18Fixture(t)
	if _, err := fixture.SQL.Exec(`
INSERT INTO gallery_submissions (id, subject_kind, subject_id, asset_id, title, alt_text, processing_state, review_state, safety_state, outcome, created_at) VALUES
('01990000-0000-7000-8800-000000000001', 'user', 'user-1', '01990000-0000-7000-8900-000000000001', '等待项', '等待项', 'queued', 'pending', 'pending', 'pending', NOW() - INTERVAL '2 hours'),
('01990000-0000-7000-8800-000000000002', 'user', 'user-1', '01990000-0000-7000-8900-000000000002', '已发布项', '已发布项', 'ready', 'approved', 'safe', 'published', NOW() - INTERVAL '1 hour'),
('01990000-0000-7000-8800-000000000003', 'user', 'other-user', '01990000-0000-7000-8900-000000000003', '他人的投稿', '他人的投稿', 'ready', 'approved', 'safe', 'published', NOW());
INSERT INTO gallery_images (id, public_id, asset_id, title, alt_text, width, height, processing_state, review_state, publication_state, safety_state, public_rendition_ready, published_at) VALUES
('01990000-0000-7000-8a00-000000000001', 'M8x5aB12', '01990000-0000-7000-8b00-000000000001', 'Beta', 'Beta', 1600, 900, 'ready', 'approved', 'published', 'safe', TRUE, NOW()),
('01990000-0000-7000-8a00-000000000002', 'M8x5aB13', '01990000-0000-7000-8b00-000000000002', 'Alpha', 'Alpha', 1600, 900, 'ready', 'approved', 'published', 'safe', TRUE, NOW()),
('01990000-0000-7000-8a00-000000000003', 'M8x5aB14', '01990000-0000-7000-8b00-000000000003', 'Hidden', 'Hidden', 1600, 900, 'ready', 'approved', 'hidden', 'safe', TRUE, NULL);
INSERT INTO gallery_collections (id, kind, resource_kind, owner_kind, owner_id, visibility, name)
VALUES ('01990000-0000-7000-8c00-000000000001', 'gallery.favorites', 'gallery.image', 'user', 'user-1', 'private', '我的收藏');
INSERT INTO gallery_collection_members (collection_id, image_id, added_at) VALUES
('01990000-0000-7000-8c00-000000000001', '01990000-0000-7000-8a00-000000000001', NOW() - INTERVAL '2 hours'),
('01990000-0000-7000-8c00-000000000001', '01990000-0000-7000-8a00-000000000002', NOW() - INTERVAL '1 hour'),
('01990000-0000-7000-8c00-000000000001', '01990000-0000-7000-8a00-000000000003', NOW());
INSERT INTO gallery_cases (id, image_id, kind, status, reason, description, resolution_note, created_at) VALUES
('01990000-0000-7000-8d00-000000000001', '01990000-0000-7000-8a00-000000000001', 'report', 'open', '版权争议', '等待权利证明', '', NOW() - INTERVAL '2 hours'),
('01990000-0000-7000-8d00-000000000002', '01990000-0000-7000-8a00-000000000002', 'source_correction', 'resolved', '来源需要修正', '原链接失效', '已替换来源', NOW() - INTERVAL '1 hour');`); err != nil {
		t.Fatal(err)
	}

	submissions, total, err := fixture.Store.MySubmissions(context.Background(), model.Subject{Kind: "user", ID: "user-1"}, model.MySubmissionQuery{
		Page: 1, PageSize: 20, Outcome: "published", ProcessingState: "ready", ReviewState: "approved",
	})
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(submissions) != 1 || submissions[0].Title != "已发布项" {
		t.Fatalf("filtered submissions = total %d values %#v", total, submissions)
	}

	adminSubmissions, adminSubmissionTotal, err := fixture.Store.ReviewQueue(context.Background(), model.AdminSubmissionQuery{
		Page: 1, PageSize: 1, SortBy: "createdAt", SortOrder: "asc", ProcessingState: "ready", ReviewState: "approved", Outcome: "published",
	})
	if err != nil {
		t.Fatal(err)
	}
	if adminSubmissionTotal != 2 || len(adminSubmissions) != 1 || adminSubmissions[0].Title != "已发布项" {
		t.Fatalf("admin submission queue = total %d values %#v", adminSubmissionTotal, adminSubmissions)
	}

	adminCases, adminCaseTotal, err := fixture.Store.Cases(context.Background(), model.AdminCaseQuery{
		Page: 1, PageSize: 20, SortBy: "createdAt", SortOrder: "asc", Status: "open", Kind: "report", Search: "权利",
	})
	if err != nil {
		t.Fatal(err)
	}
	if adminCaseTotal != 1 || len(adminCases) != 1 || adminCases[0].Reason != "版权争议" || adminCases[0].UpdatedAt == nil {
		t.Fatalf("admin case queue = total %d values %#v", adminCaseTotal, adminCases)
	}
	caseVersion := adminCases[0].UpdatedAt.Format(time.RFC3339Nano)
	if _, err := fixture.Store.ResolveCase(context.Background(), "operator-1", "01990000-0000-7000-8d00-000000000001", model.CaseResolutionInput{
		ExpectedUpdatedAt: caseVersion, Status: "reviewing",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.Store.ResolveCase(context.Background(), "operator-2", "01990000-0000-7000-8d00-000000000001", model.CaseResolutionInput{
		ExpectedUpdatedAt: caseVersion, Status: "resolved", Note: "stale conclusion",
	}); err == nil {
		t.Fatal("stale case resolution must be rejected")
	}

	favorites, err := fixture.Store.FavoritesDetail(context.Background(), "01990000-0000-7000-8c00-000000000001", 1, 1, "title_asc")
	if err != nil {
		t.Fatal(err)
	}
	if favorites.ItemCount != 2 || len(favorites.Images) != 1 || favorites.Images[0].Title != "Alpha" {
		t.Fatalf("favorite page = %#v", favorites)
	}
	second, err := fixture.Store.FavoritesDetail(context.Background(), "01990000-0000-7000-8c00-000000000001", 2, 1, "title_asc")
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Images) != 1 || second.Images[0].Title != "Beta" {
		t.Fatalf("second favorite page = %#v", second)
	}

	adminImages, adminTotal, err := fixture.Store.AdminImages(context.Background(), model.AdminImageQuery{
		Page: 1, PageSize: 20, SortBy: "updatedAt", SortOrder: "desc", PublicationState: "hidden", SafetyState: "safe",
	})
	if err != nil {
		t.Fatal(err)
	}
	if adminTotal != 1 || len(adminImages) != 1 || adminImages[0].Title != "Hidden" {
		t.Fatalf("admin lifecycle filter = total %d values %#v", adminTotal, adminImages)
	}
	if adminImages[0].UpdatedAt == nil {
		t.Fatal("admin image must carry an optimistic concurrency timestamp")
	}
	expectedUpdatedAt := adminImages[0].UpdatedAt.Format(time.RFC3339Nano)
	updated, err := fixture.Store.UpdateAdminImage(context.Background(), "01990000-0000-7000-8a00-000000000003", model.AdminImageUpdateInput{
		ExpectedUpdatedAt: expectedUpdatedAt,
		Title:             "Hidden revised",
		Description:       "curated from the lifecycle workbench",
		AltText:           "Hidden revised",
		SourceURL:         "https://example.com/hidden",
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Title != "Hidden revised" || updated.SourceURL != "https://example.com/hidden" {
		t.Fatalf("updated admin image = %#v", updated)
	}
	if _, err := fixture.Store.UpdateAdminImage(context.Background(), "01990000-0000-7000-8a00-000000000003", model.AdminImageUpdateInput{
		ExpectedUpdatedAt: expectedUpdatedAt, Title: "stale write", AltText: "stale write",
	}); err == nil {
		t.Fatal("stale admin image update must be rejected")
	}
}
