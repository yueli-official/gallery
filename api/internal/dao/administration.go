package dao

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/yueli-official/asset/referencesync"
	"github.com/yueli-official/gallery/api/internal/galleryerr"
	"github.com/yueli-official/gallery/api/internal/model"
)

func (p *PG) AdminOverview(ctx context.Context, days int) (*model.AdminOverview, error) {
	const query = `
SELECT
    (SELECT COUNT(*) FROM gallery_submissions WHERE processing_state = 'ready' AND review_state = 'pending' AND outcome = 'pending')::int AS pending_submissions,
    (SELECT COUNT(*) FROM gallery_cases WHERE status IN ('open', 'reviewing'))::int AS open_cases,
    (SELECT COUNT(*) FROM gallery_images i WHERE ` + eligibleImage + `)::int AS published_images,
    (SELECT COUNT(*) FROM gallery_submissions WHERE processing_state = 'failed')::int AS failed_processing`
	var value *model.AdminOverview
	if err := p.db.Ctx(ctx).Raw(query).Scan(&value); err != nil {
		return nil, gerror.Wrap(err, "query gallery admin overview")
	}
	if err := p.db.Ctx(ctx).Raw(`
SELECT
    COALESCE(SUM(qualified_views), 0)::bigint AS all_time_views,
    COALESCE(SUM(qualified_views) FILTER (WHERE metric_date >= CURRENT_DATE - (? - 1) * INTERVAL '1 day'), 0)::bigint AS period_views,
    COALESCE(SUM(qualified_views) FILTER (WHERE metric_date >= CURRENT_DATE - (? * 2 - 1) * INTERVAL '1 day' AND metric_date < CURRENT_DATE - (? - 1) * INTERVAL '1 day'), 0)::bigint AS previous_period_views,
    COALESCE(SUM(favorites) FILTER (WHERE metric_date >= CURRENT_DATE - (? - 1) * INTERVAL '1 day'), 0)::bigint AS period_favorites,
    COALESCE(SUM(favorites) FILTER (WHERE metric_date >= CURRENT_DATE - (? * 2 - 1) * INTERVAL '1 day' AND metric_date < CURRENT_DATE - (? - 1) * INTERVAL '1 day'), 0)::bigint AS previous_period_favorites
FROM gallery_image_metrics_daily`, days, days, days, days, days, days).Scan(value); err != nil {
		return nil, gerror.Wrap(err, "query gallery dashboard totals")
	}
	if err := p.db.Ctx(ctx).Raw(`
SELECT day::date::text AS day,
       COALESCE(SUM(metric.qualified_views), 0)::bigint AS views,
       COALESCE(SUM(metric.favorites), 0)::bigint AS favorites
FROM generate_series(CURRENT_DATE - (? - 1) * INTERVAL '1 day', CURRENT_DATE, INTERVAL '1 day') day
LEFT JOIN gallery_image_metrics_daily metric ON metric.metric_date = day::date
GROUP BY day ORDER BY day`, days).Scan(&value.Series); err != nil {
		return nil, gerror.Wrap(err, "query gallery dashboard series")
	}
	if err := p.db.Ctx(ctx).Raw(`
SELECT image.id::text AS id, image.public_id, image.title,
       COALESCE(SUM(metric.qualified_views), 0)::bigint AS views,
       COALESCE(SUM(metric.favorites), 0)::bigint AS favorites
FROM gallery_images image
JOIN gallery_image_metrics_daily metric ON metric.image_id = image.id
WHERE metric.metric_date >= CURRENT_DATE - (? - 1) * INTERVAL '1 day'
  AND image.processing_state = 'ready'
  AND image.review_state IN ('not_required', 'approved')
  AND image.publication_state = 'published'
  AND image.safety_state = 'safe'
  AND image.public_rendition_ready
GROUP BY image.id, image.title
ORDER BY views DESC, favorites DESC, image.id
LIMIT 8`, days).Scan(&value.TopImages); err != nil {
		return nil, gerror.Wrap(err, "query gallery dashboard top images")
	}
	return value, nil
}

func (p *PG) AdminImages(ctx context.Context, input model.AdminImageQuery) ([]model.AdminImage, int, error) {
	where := []string{"i.review_state IN ('approved', 'not_required')"}
	args := []any{}
	if input.Search != "" {
		term := "%" + input.Search + "%"
		where, args = append(where, "(i.title ILIKE ? OR i.description ILIKE ? OR i.alt_text ILIKE ? OR "+taxonomySearch+")"), append(args, term, term, term, term, term, term, term)
	}
	if input.AnnotationStatus != "" {
		where = append(where, `COALESCE((SELECT c.status FROM gallery_current_annotations c WHERE c.image_id=i.id),'unmarked')=?`)
		args = append(args, input.AnnotationStatus)
	}
	if input.ProcessingState != "" {
		where, args = append(where, "i.processing_state = ?"), append(args, input.ProcessingState)
	}
	if input.ReviewState != "" {
		where, args = append(where, "i.review_state = ?"), append(args, input.ReviewState)
	}
	if input.PublicationState != "" {
		where, args = append(where, "i.publication_state = ?"), append(args, input.PublicationState)
	}
	if input.SafetyState != "" {
		where, args = append(where, "i.safety_state = ?"), append(args, input.SafetyState)
	}
	if input.CategoryID != "" {
		where, args = append(where, "EXISTS (SELECT 1 FROM gallery_image_category_assignments category_assignment WHERE category_assignment.image_id = i.id AND category_assignment.category_id = ?::uuid)"), append(args, input.CategoryID)
	}
	if input.FacetValueID != "" {
		where, args = append(where, `i.id IN (
			WITH RECURSIVE family(id) AS (
				SELECT ?::uuid UNION SELECT child.id FROM gallery_facet_values child JOIN family ON child.parent_id=family.id
			)
			SELECT a.image_id FROM family JOIN gallery_image_facet_assignments a ON a.facet_value_id=family.id)`), append(args, input.FacetValueID)
	}
	predicate := strings.Join(where, " AND ")
	count, err := p.db.GetValue(ctx, `SELECT COUNT(*) FROM gallery_images i WHERE `+predicate, args...)
	if err != nil {
		return nil, 0, gerror.Wrap(err, "count admin gallery images")
	}
	orders := map[string]map[string]string{
		"createdAt": {"asc": "i.created_at ASC, i.id ASC", "desc": "i.created_at DESC, i.id DESC"},
		"updatedAt": {"asc": "i.updated_at ASC, i.id ASC", "desc": "i.updated_at DESC, i.id DESC"},
		"title":     {"asc": "LOWER(i.title) ASC, i.id ASC", "desc": "LOWER(i.title) DESC, i.id DESC"},
		"views":     {"asc": "view_count ASC, i.id ASC", "desc": "view_count DESC, i.id DESC"},
	}
	query := adminImageSelect + ` WHERE ` + predicate + ` ORDER BY ` + orders[input.SortBy][input.SortOrder] + ` LIMIT ? OFFSET ?`
	pageArgs := append(append([]any{}, args...), input.PageSize, (input.Page-1)*input.PageSize)
	var values []model.AdminImage
	if err := p.db.Ctx(ctx).Raw(query, pageArgs...).Scan(&values); err != nil {
		return nil, 0, gerror.Wrap(err, "query admin gallery images")
	}
	return values, count.Int(), nil
}

func (p *PG) AdminImageCounts(ctx context.Context) (map[string]int, error) {
	type row struct {
		State string `orm:"state"`
		Count int    `orm:"count"`
	}
	var rows []row
	if err := p.db.Ctx(ctx).Raw(`SELECT publication_state AS state, COUNT(*)::int AS count FROM gallery_images WHERE review_state IN ('approved', 'not_required') GROUP BY publication_state`).Scan(&rows); err != nil {
		return nil, gerror.Wrap(err, "count gallery image lifecycle states")
	}
	counts := map[string]int{"all": 0, "draft": 0, "published": 0, "hidden": 0, "deleted": 0}
	for _, item := range rows {
		counts[item.State] = item.Count
		counts["all"] += item.Count
	}
	return counts, nil
}

func (p *PG) AdminImage(ctx context.Context, id string) (*model.AdminImage, error) {
	record, err := p.db.GetOne(ctx, adminImageSelect+` WHERE i.id = ?::uuid AND i.review_state IN ('approved', 'not_required')`, id)
	if err != nil {
		return nil, gerror.Wrap(err, "query admin gallery image")
	}
	value, err := recordAs[model.AdminImage](record)
	if err != nil || value == nil {
		return value, err
	}
	if err := p.db.Ctx(ctx).Raw(`
SELECT facet_value.facet_id::text AS facet_id, assignment.facet_value_id::text AS value_id
FROM gallery_image_facet_assignments assignment
JOIN gallery_facet_values facet_value ON facet_value.id = assignment.facet_value_id
WHERE assignment.image_id = ?::uuid
ORDER BY facet_value.facet_id, assignment.facet_value_id`, id).Scan(&value.Facets); err != nil {
		return nil, gerror.Wrap(err, "query admin gallery image facets")
	}
	if err := p.db.Ctx(ctx).Raw(`
SELECT tag.id::text AS id, tag.current_name AS name
FROM gallery_image_tag_assignments assignment
JOIN gallery_tags tag ON tag.id = assignment.tag_id
WHERE assignment.image_id = ?::uuid
ORDER BY tag.current_name`, id).Scan(&value.Tags); err != nil {
		return nil, gerror.Wrap(err, "query admin gallery image tags")
	}
	return value, nil
}

func (p *PG) SetImagePrimaryCategory(ctx context.Context, imageID, categoryID string) error {
	return p.db.Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		tx = tx.Ctx(ctx)
		image, err := tx.Ctx(ctx).GetOne(`SELECT id FROM gallery_images WHERE id = ?::uuid AND publication_state <> 'deleted' FOR UPDATE`, imageID)
		if err != nil {
			return gerror.Wrap(err, "lock gallery image classification")
		}
		if len(image) == 0 {
			return galleryerr.NotFound("image", imageID)
		}
		category, err := tx.Ctx(ctx).GetValue(`SELECT EXISTS (SELECT 1 FROM gallery_categories WHERE id = ?::uuid AND status = 'active')`, categoryID)
		if err != nil {
			return gerror.Wrap(err, "validate gallery primary category")
		}
		if !category.Bool() {
			return galleryerr.NotFound("category", categoryID)
		}
		if _, err := tx.Ctx(ctx).Exec(`INSERT INTO gallery_image_category_assignments (image_id, category_id) VALUES (?::uuid, ?::uuid) ON CONFLICT DO NOTHING`, imageID, categoryID); err != nil {
			return gerror.Wrap(err, "assign gallery image category")
		}
		if _, err := tx.Ctx(ctx).Exec(`INSERT INTO gallery_image_primary_categories (image_id, category_id) VALUES (?::uuid, ?::uuid) ON CONFLICT (image_id) DO UPDATE SET category_id = EXCLUDED.category_id`, imageID, categoryID); err != nil {
			return gerror.Wrap(err, "set gallery image primary category")
		}
		_, err = tx.Ctx(ctx).Exec(`UPDATE gallery_images SET updated_at = NOW() WHERE id = ?::uuid`, imageID)
		return gerror.Wrap(err, "touch gallery image classification")
	})
}

func (p *PG) UpdateAdminImage(ctx context.Context, id string, input model.AdminImageUpdateInput) (*model.AdminImage, error) {
	err := p.changeReferences(ctx, []referencesync.OwnerKey{{RefType: "gallery-image", RefID: id}}, func(sets []referencesync.ObjectSet) ([]referencesync.ObjectSet, error) {
		sets[0].Label = input.Title
		return sets, nil
	}, func(ctx context.Context, tx gdb.TX) error {
		tx = tx.Ctx(ctx)
		if input.MetadataCaseID != "" {
			record, err := tx.GetOne(`UPDATE gallery_cases SET status='resolved', operator_sub=?, resolution_note=?, resolved_at=NOW(), updated_at=NOW()
             WHERE id=?::uuid AND image_id=?::uuid AND kind='metadata_correction' AND status IN ('open','reviewing') AND updated_at=?::timestamptz RETURNING id`, input.Operator, input.MetadataCaseNote, input.MetadataCaseID, id, input.MetadataCaseVersion)
			if err != nil {
				return err
			}
			if len(record) == 0 {
				return galleryerr.Conflict("case_version")
			}
		}

		if input.PublicationState == "hidden" {
			if err := lockUnusedPresentationImage(tx, id); err != nil {
				return err
			}
		}
		record, err := tx.GetOne(`
UPDATE gallery_images
SET title = ?, description = ?, alt_text = ?, source_url = NULLIF(?, ''), updated_at = NOW(),
 publication_state = COALESCE(NULLIF(?, ''), publication_state),
 published_at = CASE WHEN ? = 'published' THEN COALESCE(published_at, NOW()) ELSE published_at END,
 hidden_at = CASE WHEN ? = 'hidden' THEN NOW() WHEN ? = 'published' THEN NULL ELSE hidden_at END
WHERE id = ?::uuid AND updated_at = ?::timestamptz AND publication_state <> 'deleted'
  AND review_state IN ('approved', 'not_required')
  AND (? <> 'published' OR (processing_state = 'ready' AND safety_state = 'safe'))
RETURNING id`, input.Title, input.Description, input.AltText, input.SourceURL,
			input.PublicationState, input.PublicationState, input.PublicationState, input.PublicationState,
			id, input.ExpectedUpdatedAt, input.PublicationState)
		if err != nil {
			return gerror.Wrap(err, "update admin gallery image")
		}
		if len(record) == 0 {
			return galleryerr.Conflict("image_version")
		}
		if input.PublicationState == "hidden" {
			if _, err := tx.Exec(`INSERT INTO gallery_cases (id, image_id, kind, status, reporter_kind, reporter_id, reason, operator_sub)
VALUES (?::uuid, ?::uuid, 'takedown', 'resolved', 'operator', ?, '管理员在图片编辑中下架', ?)`, newIdentifier(), id, input.Operator, input.Operator); err != nil {
				return err
			}
		}
		if input.Classification == nil {
			return nil
		}

		classificationInput := input.Classification
		catalog, err := tx.GetOne(`SELECT revision FROM gallery_classification_catalogs WHERE catalog_key = 'gallery' FOR SHARE`)
		if err != nil {
			return gerror.Wrap(err, "lock image classification revision")
		}
		if len(catalog) == 0 || catalog["revision"].Uint64() != classificationInput.CatalogRevision {
			return galleryerr.Conflict("classification_revision")
		}
		category, err := tx.GetValue(`SELECT EXISTS (SELECT 1 FROM gallery_categories WHERE id = ?::uuid AND status = 'active')`, classificationInput.PrimaryCategoryID)
		if err != nil {
			return gerror.Wrap(err, "validate gallery image primary category")
		}
		if !category.Bool() {
			return galleryerr.NotFound("category", classificationInput.PrimaryCategoryID)
		}
		if _, err := tx.Ctx(ctx).Exec(`INSERT INTO gallery_image_category_assignments (image_id, category_id) VALUES (?::uuid, ?::uuid) ON CONFLICT DO NOTHING`, id, classificationInput.PrimaryCategoryID); err != nil {
			return gerror.Wrap(err, "assign gallery image primary category")
		}
		if _, err := tx.Ctx(ctx).Exec(`INSERT INTO gallery_image_primary_categories (image_id, category_id) VALUES (?::uuid, ?::uuid) ON CONFLICT (image_id) DO UPDATE SET category_id = EXCLUDED.category_id`, id, classificationInput.PrimaryCategoryID); err != nil {
			return gerror.Wrap(err, "update gallery image primary category")
		}

		for _, valueID := range classificationInput.FacetValueIDs {
			facetID, err := tx.GetValue(`SELECT facet_id::text FROM gallery_facet_values WHERE id = ?::uuid AND status = 'active'`, valueID)
			if err != nil {
				return gerror.Wrap(err, "validate gallery image facet value")
			}
			if facetID.String() == "" {
				return galleryerr.NotFound("facet_value", valueID)
			}
		}
		if _, err := tx.Ctx(ctx).Exec(`DELETE FROM gallery_image_facet_assignments WHERE image_id = ?::uuid`, id); err != nil {
			return gerror.Wrap(err, "replace gallery image facets")
		}
		for _, valueID := range classificationInput.FacetValueIDs {
			if _, err := tx.Ctx(ctx).Exec(`INSERT INTO gallery_image_facet_assignments (image_id, facet_value_id) VALUES (?::uuid, ?::uuid)`, id, valueID); err != nil {
				return gerror.Wrap(err, "assign gallery image facet")
			}
		}

		for _, tagID := range classificationInput.TagIDs {
			tag, err := tx.GetValue(`SELECT EXISTS (SELECT 1 FROM gallery_tags WHERE id = ?::uuid AND status = 'active')`, tagID)
			if err != nil {
				return gerror.Wrap(err, "validate gallery image tag")
			}
			if !tag.Bool() {
				return galleryerr.NotFound("tag", tagID)
			}
		}
		if _, err := tx.Ctx(ctx).Exec(`DELETE FROM gallery_image_tag_assignments WHERE image_id = ?::uuid`, id); err != nil {
			return gerror.Wrap(err, "replace gallery image tags")
		}
		for _, tagID := range classificationInput.TagIDs {
			if _, err := tx.Ctx(ctx).Exec(`INSERT INTO gallery_image_tag_assignments (image_id, tag_id) VALUES (?::uuid, ?::uuid) ON CONFLICT DO NOTHING`, id, tagID); err != nil {
				return gerror.Wrap(err, "assign gallery image tag")
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return p.AdminImage(ctx, id)
}

func (p *PG) DeleteAdminImage(ctx context.Context, operator, id, expectedUpdatedAt string) error {
	return p.changeReferences(ctx, []referencesync.OwnerKey{{RefType: "gallery-image", RefID: id}}, func(sets []referencesync.ObjectSet) ([]referencesync.ObjectSet, error) {
		sets[0].Assets = []referencesync.ObjectAsset{}
		return sets, nil
	}, func(ctx context.Context, tx gdb.TX) error {
		if err := lockUnusedPresentationImage(tx.Ctx(ctx), id); err != nil {
			return err
		}
		result, err := tx.Exec(`
WITH deleted AS (
    UPDATE gallery_images
    SET publication_state = 'deleted', deleted_at = NOW(), updated_at = NOW()
    WHERE id = ?::uuid
      AND updated_at = ?::timestamptz
      AND publication_state <> 'deleted'
    RETURNING id
)
INSERT INTO gallery_cases (id, image_id, kind, status, reporter_kind, reporter_id, reason, operator_sub)
SELECT ?::uuid, id, 'takedown', 'resolved', 'operator', ?, '管理员删除图片', ? FROM deleted`,
			id, expectedUpdatedAt, newIdentifier(), operator, operator)
		if err != nil {
			return gerror.Wrap(err, "delete admin gallery image")
		}
		rows, err := result.RowsAffected()
		if err != nil {
			return gerror.Wrap(err, "read gallery image delete result")
		}
		if rows == 0 {
			return galleryerr.Conflict("image_version")
		}
		linked, err := tx.GetAll(`SELECT id::text FROM gallery_submissions WHERE image_id=?::uuid ORDER BY id FOR UPDATE`, id)
		if err != nil {
			return err
		}
		for _, row := range linked {
			if err = p.clearReferencesTx(ctx, tx, "gallery-submission-image", row["id"].String()); err != nil {
				return err
			}
		}
		return nil
	})
}
