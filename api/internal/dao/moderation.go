package dao

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/lib/pq"
	"github.com/yueli-official/asset/referencesync"
	"github.com/yueli-official/foundation/go/identifier"
	"github.com/yueli-official/gallery/api/internal/galleryerr"
	"github.com/yueli-official/gallery/api/internal/model"
)

func (p *PG) CreateCase(ctx context.Context, subject model.Subject, imageID string, input model.CaseInput) (*model.Case, error) {
	const query = `INSERT INTO gallery_cases (id, image_id, kind, reporter_kind, reporter_id, reason, description, proposed_source_url, proposed_metadata)
 SELECT ?::uuid, i.id, ?, NULLIF(?, ''), ?, ?, ?, NULLIF(?, ''), NULLIF(?, '')::jsonb
 FROM gallery_images i WHERE i.id = ?::uuid AND ` + eligibleImage + `
 RETURNING id::text, COALESCE(image_id::text, '') AS image_id,
 COALESCE((SELECT linked_image.public_id FROM gallery_images linked_image WHERE linked_image.id = image_id), '') AS image_public_id,
 COALESCE(submission_id::text, '') AS submission_id, kind, status, reason, description,
 COALESCE(proposed_source_url, '') AS proposed_source_url, COALESCE(proposed_metadata::text, '') AS proposed_metadata_json, resolution_note, created_at, updated_at`
	metadata := ""
	if input.ProposedMetadata != nil {
		raw, err := json.Marshal(input.ProposedMetadata)
		if err != nil {
			return nil, err
		}
		metadata = string(raw)
	}
	args := []any{newIdentifier(), input.Kind, subject.Kind, subject.ID, input.Reason, input.Description, input.ProposedSourceURL, metadata, imageID}
	var record gdb.Record
	var err error
	if input.Kind == "metadata_correction" {
		err = p.db.Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
			tx = tx.Ctx(ctx)
			if _, err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtextextended(?, 0))`, "gallery:metadata-contributor:"+subject.Kind+":"+subject.ID); err != nil {
				return err
			}
			count, err := tx.GetValue(`SELECT count(*) FROM gallery_cases WHERE kind='metadata_correction' AND reporter_kind=? AND reporter_id=? AND created_at >= NOW() - INTERVAL '1 minute'`, subject.Kind, subject.ID)
			if err != nil {
				return err
			}
			if count.Int() >= 10 {
				return galleryerr.RateLimited()
			}
			image, err := tx.GetOne(`SELECT i.updated_at FROM gallery_images i WHERE i.id=?::uuid AND `+eligibleImage+` FOR SHARE`, imageID)
			if err != nil {
				return err
			}
			if len(image) == 0 {
				return galleryerr.NotFound("image", imageID)
			}
			expected, _ := time.Parse(time.RFC3339Nano, input.ProposedMetadata.ExpectedImageUpdatedAt)
			if !image["updated_at"].Time().Equal(expected) {
				return galleryerr.Conflict("image_version")
			}
			record, err = tx.GetOne(query, args...)
			return err
		})
	} else {
		record, err = p.db.GetOne(ctx, query, args...)
	}
	if err != nil {
		return nil, gerror.Wrap(err, "create gallery case")
	}
	if len(record) == 0 {
		return nil, galleryerr.NotFound("image", imageID)
	}
	return recordAs[model.Case](record)
}

func (p *PG) ReviewQueue(ctx context.Context, input model.AdminSubmissionQuery) ([]model.Submission, int, error) {
	where := []string{"TRUE"}
	args := []any{}
	if input.Search != "" {
		where, args = append(where, "(submission.title ILIKE ? OR submission.description ILIKE ? OR COALESCE(submission.source_url, '') ILIKE ?)"), append(args, "%"+input.Search+"%", "%"+input.Search+"%", "%"+input.Search+"%")
	}
	if input.ProcessingState != "" {
		where, args = append(where, "submission.processing_state = ?"), append(args, input.ProcessingState)
	}
	if input.ReviewState != "" {
		where, args = append(where, "submission.review_state = ?"), append(args, input.ReviewState)
	}
	if input.SafetyState != "" {
		where, args = append(where, "submission.safety_state = ?"), append(args, input.SafetyState)
	}
	if input.Outcome != "" {
		where, args = append(where, "submission.outcome = ?"), append(args, input.Outcome)
	}
	predicate := strings.Join(where, " AND ")
	count, err := p.db.GetValue(ctx, `SELECT COUNT(*) FROM gallery_submissions submission WHERE `+predicate, args...)
	if err != nil {
		return nil, 0, gerror.Wrap(err, "count gallery submission workbench")
	}
	orders := map[string]map[string]string{
		"createdAt": {"asc": "submission.created_at ASC, submission.id ASC", "desc": "submission.created_at DESC, submission.id DESC"},
		"updatedAt": {"asc": "submission.updated_at ASC, submission.id ASC", "desc": "submission.updated_at DESC, submission.id DESC"},
		"title":     {"asc": "LOWER(submission.title) ASC, submission.id ASC", "desc": "LOWER(submission.title) DESC, submission.id DESC"},
	}
	query := `
SELECT submission.id::text AS id, submission.subject_kind, submission.subject_id, submission.asset_id::text AS asset_id,
       COALESCE(submission.image_id::text, '') AS image_id, COALESCE((SELECT public_id FROM gallery_images WHERE id=submission.image_id), '') AS image_public_id, submission.title, submission.description,
       COALESCE(submission.source_url, '') AS source_url, submission.alt_text,
       COALESCE(primary_category.category_id::text, '') AS primary_category_id,
       submission.processing_state, submission.review_state, submission.safety_state,
       submission.outcome, submission.failure_code, submission.review_note, submission.created_at, submission.updated_at
FROM gallery_submissions submission
LEFT JOIN gallery_submission_primary_categories primary_category ON primary_category.submission_id = submission.id
WHERE ` + predicate + `
ORDER BY ` + orders[input.SortBy][input.SortOrder] + ` LIMIT ? OFFSET ?`
	pageArgs := append(append([]any{}, args...), input.PageSize, (input.Page-1)*input.PageSize)
	var values []model.Submission
	if err := p.db.Ctx(ctx).Raw(query, pageArgs...).Scan(&values); err != nil {
		return nil, 0, gerror.Wrap(err, "query gallery submission workbench")
	}
	return values, count.Int(), nil
}

func (p *PG) ReviewSubmission(ctx context.Context, operator, id string, input model.SubmissionReviewInput) (*model.Submission, error) {
	plan, err := p.planReviewReferences(ctx, id, input.Decision)
	if err != nil {
		return nil, err
	}
	var value *model.Submission
	apply := func() error {
		return p.reviewReferences(ctx, id, plan, func(ctx context.Context, tx gdb.TX) error {
			tx = tx.Ctx(ctx)
			catalog, err := tx.GetOne(`
SELECT id
FROM gallery_classification_catalogs
WHERE catalog_key = 'gallery'
FOR SHARE`)
			if err != nil {
				return gerror.Wrap(err, "lock gallery classification catalog for review")
			}
			if len(catalog) == 0 {
				return galleryerr.NotInitialized("classification_catalog")
			}
			var current *struct {
				model.Submission
				Width                int    `orm:"width"`
				Height               int    `orm:"height"`
				DominantColor        string `orm:"dominant_color"`
				PublicRenditionReady bool   `orm:"public_rendition_ready"`
			}
			if err := tx.Raw(`
SELECT id::text AS id, subject_kind, subject_id, asset_id::text AS asset_id,
       COALESCE(image_id::text, '') AS image_id, COALESCE((SELECT linked_image.public_id FROM gallery_images linked_image WHERE linked_image.id = image_id), '') AS image_public_id, title, description, COALESCE(source_url, '') AS source_url,
	   alt_text, COALESCE((SELECT category_id::text FROM gallery_submission_primary_categories
	     WHERE submission_id = gallery_submissions.id), '') AS primary_category_id,
	   processing_state, review_state, safety_state,
       outcome, failure_code, review_note, created_at, updated_at, width, height, dominant_color, public_rendition_ready
FROM gallery_submissions WHERE id = ?::uuid FOR UPDATE`, id).Scan(&current); err != nil {
				return gerror.Wrap(err, "lock gallery submission review")
			}
			if current == nil {
				return referencesync.ErrOwnerChanged
			}
			if current.UpdatedAt == nil || !current.UpdatedAt.Time.Equal(plan.updatedAt) {
				return referencesync.ErrOwnerChanged
			}
			if current.ReviewState != "pending" || current.Outcome != "pending" {
				if input.Decision == "approve" && current.ReviewState == "approved" && current.Outcome == "published" && current.ImageID != "" {
					value = &current.Submission
				}
				return nil
			}
			if input.Decision == "reject" {
				record, err := tx.GetOne(`
UPDATE gallery_submissions
SET review_state = 'rejected', outcome = 'rejected', review_note = ?, reviewed_by = ?, reviewed_at = NOW(), updated_at = NOW()
WHERE id = ?::uuid
RETURNING id::text AS id, subject_kind, subject_id, asset_id::text AS asset_id,
          COALESCE(image_id::text, '') AS image_id, COALESCE((SELECT linked_image.public_id FROM gallery_images linked_image WHERE linked_image.id = image_id), '') AS image_public_id, title, description, COALESCE(source_url, '') AS source_url,
		  alt_text, COALESCE((SELECT category_id::text FROM gallery_submission_primary_categories
		    WHERE submission_id = gallery_submissions.id), '') AS primary_category_id,
		  processing_state, review_state, safety_state,
          outcome, failure_code, review_note, created_at, updated_at`, input.Note, operator, id)
				if err != nil {
					return gerror.Wrap(err, "reject gallery submission")
				}
				value, err = recordAs[model.Submission](record)
				if err != nil {
					return err
				}
				return p.publishSubmissionReviewedTx(ctx, tx, value, input.Decision)
			}
			if current.ProcessingState != "ready" || !current.PublicRenditionReady || current.Width <= 0 || current.Height <= 0 || !oneOf(current.SafetyState, "safe", "uncertain") {
				return nil
			}
			if _, err := tx.Ctx(ctx).Exec(`
SELECT pg_advisory_xact_lock(hashtextextended(encode(exact_sha256, 'hex'), 0))
FROM gallery_submissions WHERE id = ?::uuid`, id); err != nil {
				return gerror.Wrap(err, "lock gallery exact duplicate hash")
			}
			duplicateValue, err := tx.GetValue(`
SELECT public_image.id::text
FROM gallery_submissions source
JOIN gallery_images public_image ON public_image.exact_sha256 = source.exact_sha256
WHERE source.id = ?::uuid AND source.exact_sha256 IS NOT NULL
LIMIT 1`, id)
			if err != nil {
				return gerror.Wrap(err, "find exact gallery duplicate")
			}
			duplicateID := duplicateValue.String()
			if duplicateID != "" {
				image, err := tx.GetOne(`SELECT asset_id::text,title,deleted_at IS NOT NULL OR publication_state='deleted' AS deleted FROM gallery_images WHERE id=?::uuid FOR UPDATE`, duplicateID)
				if err != nil {
					return err
				}
				if len(image) == 0 || image["deleted"].Bool() {
					return galleryerr.Conflict("image_deleted")
				}
				if duplicateID != plan.imageID || image["asset_id"].String() != plan.imageAsset || image["title"].String() != plan.imageTitle {
					return referencesync.ErrOwnerChanged
				}
			} else if !plan.newImage {
				return referencesync.ErrOwnerChanged
			}
			imageID := duplicateID
			outcome := "duplicate"
			if imageID == "" {
				record, err := tx.GetOne(`
INSERT INTO gallery_images (
    id, public_id, asset_id, origin_submission_id, title, description, source_url, alt_text, width, height,
    dominant_color, processing_state, review_state, publication_state, safety_state,
    public_rendition_ready, exact_sha256, pdq_hash, published_at
)
SELECT ?::uuid, ?, asset_id, id, title, description, source_url, alt_text, width, height,
       dominant_color, 'ready', 'approved', 'published', 'safe', FALSE, exact_sha256, pdq_hash, NOW()
FROM gallery_submissions WHERE id = ?::uuid
RETURNING id::text AS id`, plan.imageID, plan.imagePublicKey, id)
				if err != nil {
					return gerror.Wrap(err, "publish approved gallery submission")
				}
				imageID = record["id"].String()
				outcome = "published"
				if _, err := tx.Ctx(ctx).Exec(`
INSERT INTO gallery_image_category_assignments (image_id, category_id)
SELECT ?::uuid, category_id
FROM gallery_submission_category_assignments
WHERE submission_id = ?::uuid`, imageID, id); err != nil {
					return gerror.Wrap(err, "copy approved gallery categories")
				}
				if _, err := tx.Ctx(ctx).Exec(`
INSERT INTO gallery_image_primary_categories (image_id, category_id)
SELECT ?::uuid, category_id
FROM gallery_submission_primary_categories
WHERE submission_id = ?::uuid`, imageID, id); err != nil {
					return gerror.Wrap(err, "copy approved gallery primary category")
				}
				if _, err := tx.Ctx(ctx).Exec(`
INSERT INTO gallery_image_facet_assignments (image_id, facet_value_id)
SELECT ?::uuid, facet_value_id
FROM gallery_submission_facet_assignments
WHERE submission_id = ?::uuid`, imageID, id); err != nil {
					return gerror.Wrap(err, "copy approved gallery facets")
				}
				if _, err := tx.Ctx(ctx).Exec(`
INSERT INTO gallery_image_tag_assignments (image_id, tag_id)
SELECT ?::uuid, tag_id
FROM gallery_submission_tag_assignments
WHERE submission_id = ?::uuid`, imageID, id); err != nil {
					return gerror.Wrap(err, "copy approved gallery tags")
				}
			}
			record, err := tx.GetOne(`
UPDATE gallery_submissions
SET review_state = 'approved', safety_state = 'safe', outcome = ?, image_id = ?::uuid,
    review_note = ?, reviewed_by = ?, reviewed_at = NOW(), updated_at = NOW()
WHERE id = ?::uuid
RETURNING id::text AS id, subject_kind, subject_id, asset_id::text AS asset_id,
          COALESCE(image_id::text, '') AS image_id, COALESCE((SELECT linked_image.public_id FROM gallery_images linked_image WHERE linked_image.id = image_id), '') AS image_public_id, title, description, COALESCE(source_url, '') AS source_url,
		  alt_text, COALESCE((SELECT category_id::text FROM gallery_submission_primary_categories
		    WHERE submission_id = gallery_submissions.id), '') AS primary_category_id,
		  processing_state, review_state, safety_state,
          outcome, failure_code, review_note, created_at, updated_at`, outcome, imageID, input.Note, operator, id)
			if err != nil {
				return gerror.Wrap(err, "complete gallery submission review")
			}
			value, err = recordAs[model.Submission](record)
			if err != nil {
				return err
			}
			return p.publishSubmissionReviewedTx(ctx, tx, value, input.Decision)
		})
	}
	if plan.newImage {
		_, err = identifier.Allocate(ctx, identifier.CompactURLV1, func(ctx context.Context, key identifier.Key) (identifier.ClaimResult, error) {
			plan.imagePublicKey = key.String()
			for i := range plan.sets {
				if plan.sets[i].RefType == "gallery-image" {
					plan.sets[i].URL = p.referenceSet("gallery-image", plan.imageID, plan.imageTitle, "/images/"+plan.imagePublicKey, plan.imageAsset).URL
				}
			}
			err := apply()
			var conflict *pq.Error
			if errors.As(err, &conflict) && conflict.Code == "23505" && conflict.Constraint == "gallery_images_public_id_unique" {
				return identifier.Collision, nil
			}
			if err != nil {
				return 0, err
			}
			return identifier.Claimed, nil
		})
	} else {
		err = apply()
	}

	return value, err
}

func (p *PG) MarkImagePublicRenditionReady(ctx context.Context, imageID string) error {
	result, err := p.db.Exec(ctx, `
UPDATE gallery_images
SET public_rendition_ready = TRUE, updated_at = NOW()
WHERE id = ?::uuid AND publication_state = 'published'`, imageID)
	if err != nil {
		return gerror.Wrap(err, "mark gallery image public rendition ready")
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return gerror.Wrap(err, "read gallery rendition readiness result")
	}
	if rows == 0 {
		return galleryerr.InvalidState("image", "not_published")
	}
	return nil
}

func (p *PG) HideImage(ctx context.Context, operator, id, reason string) error {
	return p.changeReferences(ctx, []referencesync.OwnerKey{{RefType: "gallery-image", RefID: id}}, unchangedReferences, func(ctx context.Context, tx gdb.TX) error {
		if err := lockUnusedPresentationImage(tx.Ctx(ctx), id); err != nil {
			return err
		}
		result, err := tx.Exec(`
WITH hidden AS (
    UPDATE gallery_images
    SET publication_state = 'hidden', hidden_at = NOW(), updated_at = NOW()
    WHERE id = ?::uuid AND publication_state = 'published'
    RETURNING id
)
INSERT INTO gallery_cases (id, image_id, kind, status, reporter_kind, reporter_id, reason, operator_sub)
SELECT ?::uuid, id, 'takedown', 'resolved', 'operator', ?, ?, ? FROM hidden`,
			id, newIdentifier(), operator, reason, operator)
		if err != nil {
			return gerror.Wrap(err, "hide public gallery image")
		}
		rows, err := result.RowsAffected()
		if err != nil {
			return gerror.Wrap(err, "read gallery hide result")
		}
		if rows == 0 {
			return galleryerr.InvalidState("image", "not_published")
		}
		return nil
	})
}

func (p *PG) Cases(ctx context.Context, input model.AdminCaseQuery) ([]model.Case, int, error) {
	where := []string{"TRUE"}
	args := []any{}
	if input.Status != "all" {
		where, args = append(where, "status = ?"), append(args, input.Status)
	}
	if input.Kind != "" {
		where, args = append(where, "kind = ?"), append(args, input.Kind)
	}
	if input.Search != "" {
		where, args = append(where, "(reason ILIKE ? OR description ILIKE ? OR resolution_note ILIKE ?)"), append(args, "%"+input.Search+"%", "%"+input.Search+"%", "%"+input.Search+"%")
	}
	predicate := strings.Join(where, " AND ")
	count, err := p.db.GetValue(ctx, `SELECT COUNT(*) FROM gallery_cases WHERE `+predicate, args...)
	if err != nil {
		return nil, 0, gerror.Wrap(err, "count gallery cases")
	}
	orders := map[string]map[string]string{
		"createdAt": {"asc": "created_at ASC, id ASC", "desc": "created_at DESC, id DESC"},
		"updatedAt": {"asc": "updated_at ASC, id ASC", "desc": "updated_at DESC, id DESC"},
		"kind":      {"asc": "kind ASC, id ASC", "desc": "kind DESC, id DESC"},
		"status":    {"asc": "status ASC, id ASC", "desc": "status DESC, id DESC"},
	}
	query := `
SELECT id::text AS id, COALESCE(image_id::text, '') AS image_id, COALESCE((SELECT linked_image.public_id FROM gallery_images linked_image WHERE linked_image.id = image_id), '') AS image_public_id,
       COALESCE(submission_id::text, '') AS submission_id, kind, status, reason, description,
       COALESCE(proposed_source_url, '') AS proposed_source_url, COALESCE(proposed_metadata::text, '') AS proposed_metadata_json, resolution_note, created_at, updated_at
FROM gallery_cases WHERE ` + predicate + `
ORDER BY ` + orders[input.SortBy][input.SortOrder] + ` LIMIT ? OFFSET ?`
	pageArgs := append(append([]any{}, args...), input.PageSize, (input.Page-1)*input.PageSize)
	var values []model.Case
	if err := p.db.Ctx(ctx).Raw(query, pageArgs...).Scan(&values); err != nil {
		return nil, 0, gerror.Wrap(err, "query gallery cases")
	}
	return values, count.Int(), nil
}

func (p *PG) ResolveCase(ctx context.Context, operator, id string, input model.CaseResolutionInput) (*model.Case, error) {
	resolvedAt := "NULL"
	if input.Status == "resolved" || input.Status == "dismissed" {
		resolvedAt = "NOW()"
	}
	query := `
UPDATE gallery_cases
SET status = ?, operator_sub = ?, resolution_note = ?, resolved_at = ` + resolvedAt + `, updated_at = NOW()
WHERE id = ?::uuid AND status IN ('open', 'reviewing') AND updated_at = ?::timestamptz AND NOT (kind='metadata_correction' AND ?='resolved')
RETURNING id::text AS id, COALESCE(image_id::text, '') AS image_id, COALESCE((SELECT linked_image.public_id FROM gallery_images linked_image WHERE linked_image.id = image_id), '') AS image_public_id,
          COALESCE(submission_id::text, '') AS submission_id, kind, status, reason, description,
          COALESCE(proposed_source_url, '') AS proposed_source_url, COALESCE(proposed_metadata::text, '') AS proposed_metadata_json, resolution_note, created_at, updated_at`
	record, err := p.db.GetOne(ctx, query, input.Status, operator, input.Note, id, input.ExpectedUpdatedAt, input.Status)
	if err != nil {
		return nil, gerror.Wrap(err, "resolve gallery case")
	}
	value, err := recordAs[model.Case](record)
	if err != nil {
		return nil, err
	}
	if value == nil {
		return nil, galleryerr.Conflict("case_version")
	}
	return value, nil
}
