package dao

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/lib/pq"
	"github.com/yueli-official/foundation/go/classification"
	"github.com/yueli-official/gallery/api/internal/model"
)

const eligibleImage = `
i.processing_state = 'ready'
AND i.review_state IN ('not_required', 'approved')
AND i.publication_state = 'published'
AND i.safety_state = 'safe'
AND i.public_rendition_ready`

const imageCardSelect = `
SELECT i.id, i.public_id, i.asset_id, i.title, i.alt_text, i.width, i.height, i.dominant_color, i.published_at, i.updated_at,
       COALESCE(primary_category.id::text, '') AS primary_category_id,
       COALESCE(primary_category.name, '') AS primary_category,
       COALESCE(primary_category.slug, '') AS primary_category_slug,
       COALESCE(metric.view_count, 0)::bigint AS view_count,
       COALESCE(metric.favorite_count, 0)::bigint AS favorite_count
FROM gallery_images i
LEFT JOIN LATERAL (
    SELECT category.id, category.name, category.slug
    FROM gallery_image_primary_categories primary_assignment
    JOIN gallery_categories category ON category.id = primary_assignment.category_id
    WHERE primary_assignment.image_id = i.id
) primary_category ON TRUE
LEFT JOIN LATERAL (
    SELECT COALESCE(SUM(m.qualified_views), 0) AS view_count,
           COALESCE(SUM(m.favorites), 0) AS favorite_count
    FROM gallery_image_metrics_daily m
    WHERE m.image_id = i.id
) metric ON TRUE`

const adminImageSelect = `
SELECT i.id::text AS id, i.public_id, i.asset_id::text AS asset_id, i.title, i.description,
       COALESCE((SELECT c.status FROM gallery_current_annotations c WHERE c.image_id=i.id),'unmarked') AS annotation_status,
       COALESCE(i.source_url, '') AS source_url, i.alt_text, i.width, i.height, i.dominant_color,
       i.processing_state, i.review_state, i.publication_state, i.safety_state,
       i.public_rendition_ready, i.published_at, i.created_at, i.updated_at,
       COALESCE(primary_category.id::text, '') AS primary_category_id,
       COALESCE(primary_category.name, '') AS primary_category,
       COALESCE(primary_category.slug, '') AS primary_category_slug,
       COALESCE(metric.view_count, 0)::bigint AS view_count,
       COALESCE(metric.favorite_count, 0)::bigint AS favorite_count
FROM gallery_images i
LEFT JOIN LATERAL (
    SELECT category.id, category.name, category.slug
    FROM gallery_image_primary_categories primary_assignment
    JOIN gallery_categories category ON category.id = primary_assignment.category_id
    WHERE primary_assignment.image_id = i.id
) primary_category ON TRUE
LEFT JOIN LATERAL (
    SELECT COALESCE(SUM(m.qualified_views), 0) AS view_count,
           COALESCE(SUM(m.favorites), 0) AS favorite_count
    FROM gallery_image_metrics_daily m
    WHERE m.image_id = i.id
) metric ON TRUE`

func (p *PG) RandomCandidates(ctx context.Context, limit int) ([]model.ImageCard, error) {
	query := imageCardSelect + ` WHERE ` + eligibleImage + ` ORDER BY i.published_at DESC, i.id DESC LIMIT ?`
	return p.cards(ctx, query, limit)
}

func (p *PG) ListImages(ctx context.Context, input model.ImageQuery, plan classification.FilterPlan) ([]model.ImageCard, int, error) {
	where, args := publicImagePredicates(input, plan)
	clause := " WHERE " + strings.Join(where, " AND ")
	countQuery := `SELECT COUNT(*) FROM gallery_images i` + clause
	count, err := p.db.GetValue(ctx, countQuery, args...)
	if err != nil {
		return nil, 0, gerror.Wrap(err, "count public gallery images")
	}
	orders := map[string]string{
		"newest": "i.published_at DESC, i.id DESC", "oldest": "i.published_at ASC, i.id ASC",
		"title_asc": "LOWER(i.title) ASC, i.id ASC", "title_desc": "LOWER(i.title) DESC, i.id DESC",
	}
	query := imageCardSelect + clause + " ORDER BY " + orders[input.Sort] + " LIMIT ? OFFSET ?"
	queryArgs := append(append([]any{}, args...), input.PageSize, (input.Page-1)*input.PageSize)
	values, err := p.cards(ctx, query, queryArgs...)
	return values, count.Int(), err
}

// A role-only assignment is searchable by its game as well as its own
// name. Only active identities participate, including every traversed level.
const taxonomySearch = `i.id IN (
    WITH RECURSIVE hits(id) AS (
        SELECT v.id FROM gallery_facet_values v
        JOIN gallery_facets f ON f.id=v.facet_id AND f.status='active'
        WHERE v.status='active' AND (v.name ILIKE ? OR v.slug ILIKE ?)
        UNION
        SELECT child.id FROM gallery_facet_values child
        JOIN hits ON hits.id=child.parent_id WHERE child.status='active'
    )
    SELECT a.image_id FROM hits JOIN gallery_image_facet_assignments a ON a.facet_value_id=hits.id
    UNION ALL
    SELECT fact.image_id FROM gallery_feature_facts fact
    JOIN gallery_feature_terms term ON term.key=fact.term_key
    WHERE term.name ILIKE ? OR array_to_string(term.aliases, ' ') ILIKE ?
)`

func publicImagePredicates(input model.ImageQuery, plan classification.FilterPlan) ([]string, []any) {
	where := []string{eligibleImage}
	args := make([]any, 0)
	switch input.Orientation {
	case "landscape":
		where = append(where, "i.width > i.height")
	case "portrait":
		where = append(where, "i.height > i.width")
	case "square":
		where = append(where, "i.width = i.height")
	}
	if input.MinLongEdge > 0 {
		where = append(where, "GREATEST(i.width,i.height) >= ?")
		args = append(args, input.MinLongEdge)
	}
	for _, group := range input.RequiredFacetGroups {
		condition := `EXISTS (SELECT 1 FROM gallery_image_facet_assignments required_assignment
			WHERE required_assignment.image_id=i.id AND required_assignment.facet_value_id=ANY(?::uuid[]))`
		if group.OwnerID == input.OmitFacetOwner && !group.KeepForCounts {
			continue
		}
		where = append(where, condition)
		args = append(args, uuidArrayLiteral(group.ValueIDs))
	}
	where, args = applyFeatureFilter(where, args, input.FeatureFilter)
	if input.Search != "" {
		where = append(where, `(i.title ILIKE ?
			OR i.description ILIKE ?
			OR i.alt_text ILIKE ?
			OR EXISTS (
				SELECT 1
				FROM gallery_image_tag_assignments search_assignment
				JOIN gallery_tags search_tag ON search_tag.id = search_assignment.tag_id
				WHERE search_assignment.image_id = i.id
				  AND search_tag.status = 'active'
				  AND (search_tag.current_name ILIKE ? OR search_tag.current_slug ILIKE ?)
			) OR `+taxonomySearch+`)`)
		term := "%" + input.Search + "%"
		args = append(args, term, term, term, term, term, term, term, term, term)
	}
	if input.Tag != "" {
		where = append(where, `EXISTS (
            SELECT 1 FROM gallery_image_tag_assignments it
            JOIN gallery_tags t ON t.id = it.tag_id
			WHERE it.image_id = i.id
			  AND (t.current_slug = ? OR LOWER(t.current_name) = LOWER(?))
			  AND t.status = 'active'
        )`)
		args = append(args, input.Tag, input.Tag)
	}
	for _, group := range plan.Groups {
		switch group.Kind {
		case classification.FilterGroupCategory:
			where = append(where, `EXISTS (
                SELECT 1
                FROM gallery_image_category_assignments category_assignment
                WHERE category_assignment.image_id = i.id
                  AND category_assignment.category_id = ANY(?::uuid[])
            )`)
			args = append(args, uuidArrayLiteral(group.ValueIDs))
		case classification.FilterGroupFacet:
			where = append(where, `EXISTS (
                SELECT 1
                FROM gallery_image_facet_assignments facet_assignment
                JOIN gallery_facet_values facet_value ON facet_value.id = facet_assignment.facet_value_id
                WHERE facet_assignment.image_id = i.id
                  AND facet_value.facet_id = ?::uuid
                  AND facet_assignment.facet_value_id = ANY(?::uuid[])
            )`)
			args = append(args, group.OwnerID, uuidArrayLiteral(group.ValueIDs))
		}
	}
	return where, args
}

func uuidArrayLiteral(values []string) string {
	return "{" + strings.Join(values, ",") + "}"
}

func (p *PG) Image(ctx context.Context, id, userID string) (*model.ImageDetail, error) {
	query := `
SELECT card.*, outer_image.description, COALESCE(outer_image.source_url, '') AS source_url,
       outer_image.focus_x, outer_image.focus_y,
       (? <> '' AND EXISTS (
           SELECT 1 FROM gallery_collections c
           JOIN gallery_collection_members member ON member.collection_id = c.id
           WHERE c.kind = 'gallery.favorites' AND c.owner_id = ? AND member.image_id = outer_image.id
       )) AS favorited
FROM gallery_images outer_image
JOIN LATERAL (` + imageCardSelect + ` WHERE i.id = outer_image.id) card ON TRUE
WHERE outer_image.id = ? AND ` + strings.ReplaceAll(eligibleImage, "i.", "outer_image.")
	var value *model.ImageDetail
	if err := p.db.Ctx(ctx).Raw(query, userID, userID, id).Scan(&value); err != nil {
		return nil, gerror.Wrap(err, "query public gallery image")
	}
	if value == nil {
		return nil, nil
	}
	var tags []struct {
		Name string `orm:"name"`
	}
	if err := p.db.Ctx(ctx).Raw(`
SELECT t.current_name AS name FROM gallery_tags t
JOIN gallery_image_tag_assignments it ON it.tag_id = t.id
WHERE it.image_id = ? ORDER BY t.current_name`, id).Scan(&tags); err != nil {
		return nil, gerror.Wrap(err, "query gallery image tags")
	}
	value.Tags = make([]string, 0, len(tags))
	for _, tag := range tags {
		value.Tags = append(value.Tags, tag.Name)
	}
	if err := p.db.Ctx(ctx).Raw(`
SELECT value.facet_id::text AS facet_id, assignment.facet_value_id::text AS value_id
FROM gallery_image_facet_assignments assignment
JOIN gallery_facet_values value ON value.id = assignment.facet_value_id
WHERE assignment.image_id = ?::uuid
ORDER BY value.facet_id, assignment.facet_value_id`, id).Scan(&value.Facets); err != nil {
		return nil, gerror.Wrap(err, "query gallery image facets")
	}
	annotations, err := p.featureSubjects(ctx, id)
	if err != nil {
		return nil, gerror.Wrap(err, "query gallery image annotations")
	}
	value.Annotations = annotations
	return value, nil
}

func (p *PG) RelatedImages(ctx context.Context, id string, limit int) ([]model.RelatedImage, error) {
	type relatedRow struct {
		model.ImageCard
		SamePrimary  bool           `orm:"same_primary"`
		SharedFacets pq.StringArray `orm:"shared_facets"`
		SharedTags   pq.StringArray `orm:"shared_tags"`
	}
	query := `
WITH source AS (
    SELECT source_image.id,
           (SELECT category_id FROM gallery_image_primary_categories WHERE image_id = source_image.id) AS primary_category_id
    FROM gallery_images source_image
    WHERE source_image.id = ?::uuid AND ` + strings.ReplaceAll(eligibleImage, "i.", "source_image.") + `
), candidate_signals AS (
    SELECT candidate.id,
           COALESCE(candidate_primary.category_id = source.primary_category_id, FALSE) AS same_primary,
           COALESCE((
               SELECT ARRAY_AGG(DISTINCT facet_value.name ORDER BY facet_value.name)
               FROM gallery_image_facet_assignments candidate_facet
               JOIN gallery_image_facet_assignments source_facet
                 ON source_facet.image_id = source.id
                AND source_facet.facet_value_id = candidate_facet.facet_value_id
               JOIN gallery_facet_values facet_value ON facet_value.id = candidate_facet.facet_value_id
               WHERE candidate_facet.image_id = candidate.id
           ), ARRAY[]::text[]) AS shared_facets,
           COALESCE((
               SELECT ARRAY_AGG(DISTINCT tag.current_name ORDER BY tag.current_name)
               FROM gallery_image_tag_assignments candidate_tag
               JOIN gallery_image_tag_assignments source_tag
                 ON source_tag.image_id = source.id
                AND source_tag.tag_id = candidate_tag.tag_id
               JOIN gallery_tags tag ON tag.id = candidate_tag.tag_id
               WHERE candidate_tag.image_id = candidate.id
           ), ARRAY[]::text[]) AS shared_tags
    FROM gallery_images candidate
    CROSS JOIN source
    LEFT JOIN gallery_image_primary_categories candidate_primary ON candidate_primary.image_id = candidate.id
    WHERE candidate.id <> source.id AND ` + strings.ReplaceAll(eligibleImage, "i.", "candidate.") + `
), ranked AS (
    SELECT candidate_signals.*,
           (CASE WHEN same_primary THEN 40 ELSE 0 END)
             + CARDINALITY(shared_facets) * 12
             + CARDINALITY(shared_tags) * 6 AS relationship_score
    FROM candidate_signals
)
SELECT card.*, ranked.same_primary, ranked.shared_facets, ranked.shared_tags
FROM ranked
JOIN LATERAL (` + imageCardSelect + ` WHERE i.id = ranked.id) card ON TRUE
ORDER BY ranked.relationship_score DESC, card.published_at DESC, card.id DESC
LIMIT ?`
	var rows []relatedRow
	if err := p.db.Ctx(ctx).Raw(query, id, limit).Scan(&rows); err != nil {
		return nil, gerror.Wrap(err, "query related gallery images")
	}
	values := make([]model.RelatedImage, 0, len(rows))
	for _, row := range rows {
		reasons := make([]model.RelatedImageReason, 0, 3)
		if row.SamePrimary && row.PrimaryCategory != "" {
			reasons = append(reasons, model.RelatedImageReason{Kind: "primary_category", Label: "同属" + row.PrimaryCategory})
		}
		for _, value := range row.SharedFacets {
			if len(reasons) == 3 {
				break
			}
			reasons = append(reasons, model.RelatedImageReason{Kind: "facet", Label: "共享属性：" + value})
		}
		for _, value := range row.SharedTags {
			if len(reasons) == 3 {
				break
			}
			reasons = append(reasons, model.RelatedImageReason{Kind: "tag", Label: "共享标签：" + value})
		}
		values = append(values, model.RelatedImage{ImageCard: row.ImageCard, Reasons: reasons})
	}
	return values, nil
}

func (p *PG) HasTombstone(ctx context.Context, id string) (bool, error) {
	count, err := p.db.Model("gallery_image_tombstones").Ctx(ctx).Where("image_id", id).Count()
	return count > 0, err
}

func (p *PG) PublishedImageCandidates(ctx context.Context, afterID string, limit int) ([]model.ImagePublicationCandidate, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	args := []any{}
	// Completed publications need no backfill. Reposting the whole collection
	// exhausts Asset's request budget and blocks interactive downloads.
	predicate := "publication_state = 'published' AND safety_state = 'safe' AND NOT public_rendition_ready AND deleted_at IS NULL"
	if afterID != "" {
		predicate += " AND id > ?::uuid"
		args = append(args, afterID)
	}
	args = append(args, limit)
	var values []model.ImagePublicationCandidate
	if err := p.db.Ctx(ctx).Raw(`
SELECT id::text AS id, asset_id::text AS asset_id, title
FROM gallery_images
WHERE `+predicate+`
ORDER BY id
LIMIT ?`, args...).Scan(&values); err != nil {
		return nil, gerror.Wrap(err, "list gallery image publication candidates")
	}
	return values, nil
}
