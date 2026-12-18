package dao

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/lib/pq"
	"github.com/yueli-official/asset/referencesync"
	"github.com/yueli-official/gallery/api/internal/galleryerr"
	"github.com/yueli-official/gallery/api/internal/model"
)

func (p *PG) ClaimGuestSubmissions(ctx context.Context, guestSubject, userID string) (int64, error) {
	result, err := p.db.Exec(ctx, `UPDATE gallery_submissions
SET subject_kind = 'user', subject_id = ?
WHERE subject_kind = 'guest' AND subject_id = ?`, userID, guestSubject)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func (p *PG) CreateSubmission(ctx context.Context, subject model.Subject, input model.SubmissionInput, review string, dailyLimit int) (*model.Submission, error) {
	id := newIdentifier()
	const query = `
INSERT INTO gallery_submissions (
    id, subject_kind, subject_id, asset_id, title, description, source_url, alt_text, review_state
)
VALUES (?::uuid, ?, ?, ?::uuid, ?, ?, NULLIF(?, ''), ?, ?)
RETURNING id::text AS id, subject_kind, subject_id, asset_id::text AS asset_id,
          COALESCE(image_id::text, '') AS image_id, COALESCE((SELECT linked_image.public_id FROM gallery_images linked_image WHERE linked_image.id = image_id), '') AS image_public_id, title, description, COALESCE(source_url, '') AS source_url,
          alt_text, processing_state, review_state, safety_state,
          outcome, failure_code, review_note, created_at, updated_at`
	var value *model.Submission
	err := p.createReferences(ctx, []referencesync.ObjectSet{p.referenceSet("gallery-submission-image", id, input.Title, "/submissions/"+id, input.AssetID)}, func(ctx context.Context, tx gdb.TX) error {
		tx = tx.Ctx(ctx)
		catalog, err := tx.GetOne(`
SELECT revision
FROM gallery_classification_catalogs
WHERE catalog_key = 'gallery'
FOR SHARE`)
		if err != nil {
			return gerror.Wrap(err, "lock gallery classification revision")
		}
		if len(catalog) == 0 || catalog["revision"].Uint64() != input.Classification.CatalogRevision {
			return galleryerr.Conflict("classification_revision")
		}
		if _, err := tx.Ctx(ctx).Exec(`SELECT pg_advisory_xact_lock(?)`, submissionLockKey(subject.Kind, subject.ID, input.AssetID)); err != nil {
			return gerror.Wrap(err, "lock gallery pending submission identity")
		}
		pending, err := tx.GetValue(`
SELECT EXISTS (
    SELECT 1 FROM gallery_submissions
    WHERE subject_kind = ? AND subject_id = ? AND asset_id = ?::uuid AND outcome = 'pending'
)`, subject.Kind, subject.ID, input.AssetID)
		if err != nil {
			return gerror.Wrap(err, "find pending gallery asset submission")
		}
		if pending.Bool() {
			return galleryerr.Conflict("submission")
		}
		if len(input.Classification.TagCreations) != 0 {
			return galleryerr.NotInitialized("classification_tag_creation")
		}
		if subject.Kind != "operator" {
			owner := subject.ID
			if subject.Kind == "guest" {
				owner = "guest:" + owner
			}
			allowed, err := tx.GetValue("SELECT consume_submission_quota(?, ?)", owner, dailyLimit)
			if err != nil {
				return galleryerr.AbuseUnavailable()
			}
			if !allowed.Bool() {
				return galleryerr.RateLimited()
			}
		}
		record, err := tx.GetOne(query, id, subject.Kind, subject.ID, input.AssetID, input.Title, input.Description,
			input.SourceURL, input.AltText, review)
		if err != nil {
			return gerror.Wrap(err, "insert gallery submission")
		}
		value, err = recordAs[model.Submission](record)
		if err != nil {
			return err
		}
		for _, assignment := range input.Classification.Categories {
			if _, err := tx.Ctx(ctx).Exec(`
INSERT INTO gallery_submission_category_assignments (submission_id, category_id)
VALUES (?::uuid, ?::uuid)`, value.ID, assignment.CategoryID); err != nil {
				return gerror.Wrap(err, "assign gallery submission category")
			}
		}
		if input.Classification.PrimaryCategoryID != "" {
			if _, err := tx.Ctx(ctx).Exec(`
INSERT INTO gallery_submission_primary_categories (submission_id, category_id)
VALUES (?::uuid, ?::uuid)`, value.ID, input.Classification.PrimaryCategoryID); err != nil {
				return gerror.Wrap(err, "assign gallery submission primary category")
			}
			value.PrimaryCategoryID = input.Classification.PrimaryCategoryID
		}
		for _, assignment := range input.Classification.Facets {
			if _, err := tx.Ctx(ctx).Exec(`
INSERT INTO gallery_submission_facet_assignments (submission_id, facet_value_id)
VALUES (?::uuid, ?::uuid)`, value.ID, assignment.ValueID); err != nil {
				return gerror.Wrap(err, "assign gallery submission facet")
			}
		}
		for _, tag := range input.Classification.Tags {
			if _, err := tx.Ctx(ctx).Exec(`
INSERT INTO gallery_submission_tag_assignments (submission_id, tag_id)
VALUES (?::uuid, ?::uuid)`, value.ID, tag.TagID); err != nil {
				return gerror.Wrap(err, "assign gallery submission tag")
			}
		}
		for _, proposal := range input.Classification.TagProposals {
			if _, err := tx.Ctx(ctx).Exec(`
INSERT INTO gallery_tag_proposals (id, submission_id, input_value, lookup_key)
VALUES (?::uuid, ?::uuid, ?, ?)`, newIdentifier(), value.ID, proposal.DisplayValue, proposal.LookupKey); err != nil {
				return gerror.Wrap(err, "create gallery submission tag proposal")
			}
		}
		return nil
	})
	if err != nil {
		var postgresError *pq.Error
		if errors.As(err, &postgresError) && postgresError.Code == "23505" {
			// Assignment conflicts also use 23505. Only the explicit pending
			// asset check above confirms that this image was already submitted.
			return nil, galleryerr.Conflict("submission_fields")
		}
		return nil, gerror.Wrap(err, "create gallery submission")
	}
	return value, nil
}

func submissionLockKey(subjectKind, subjectID, assetID string) int64 {
	sum := sha256.Sum256([]byte(subjectKind + "\x00" + subjectID + "\x00" + assetID))
	return int64(binary.BigEndian.Uint64(sum[:8]))
}

func (p *PG) MySubmissions(ctx context.Context, subject model.Subject, input model.MySubmissionQuery) ([]model.Submission, int, error) {
	where := []string{"submission.subject_kind = ?", "submission.subject_id = ?"}
	args := []any{subject.Kind, subject.ID}
	if input.Outcome != "" {
		where, args = append(where, "submission.outcome = ?"), append(args, input.Outcome)
	}
	if input.ProcessingState != "" {
		where, args = append(where, "submission.processing_state = ?"), append(args, input.ProcessingState)
	}
	if input.ReviewState != "" {
		where, args = append(where, "submission.review_state = ?"), append(args, input.ReviewState)
	}
	predicate := strings.Join(where, " AND ")
	count, err := p.db.GetValue(ctx, `SELECT COUNT(*) FROM gallery_submissions submission WHERE `+predicate, args...)
	if err != nil {
		return nil, 0, gerror.Wrap(err, "count owned gallery submissions")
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
ORDER BY submission.created_at DESC, submission.id DESC LIMIT ? OFFSET ?`
	var values []model.Submission
	pageArgs := append(append([]any{}, args...), input.PageSize, (input.Page-1)*input.PageSize)
	if err := p.db.Ctx(ctx).Raw(query, pageArgs...).Scan(&values); err != nil {
		return nil, 0, gerror.Wrap(err, "query owned gallery submissions")
	}
	return values, count.Int(), nil
}

func (p *PG) WithdrawSubmission(ctx context.Context, subject model.Subject, id string) (*model.Submission, error) {
	current, err := p.db.GetOne(ctx, `SELECT COALESCE(image_id::text,'') AS image_id FROM gallery_submissions WHERE id=?::uuid`, id)
	if err != nil {
		return nil, err
	}
	keys := []referencesync.OwnerKey{{RefType: "gallery-submission-image", RefID: id}}
	if current["image_id"].String() != "" {
		keys = append(keys, referencesync.OwnerKey{RefType: "gallery-image", RefID: current["image_id"].String()})
	}
	var value *model.Submission
	err = p.changeReferences(ctx, keys, func(sets []referencesync.ObjectSet) ([]referencesync.ObjectSet, error) {
		for i := range sets {
			if sets[i].RefType == "gallery-submission-image" {
				sets[i].Assets = []referencesync.ObjectAsset{}
			}
		}
		return sets, nil
	}, func(ctx context.Context, tx gdb.TX) error {
		tx = tx.Ctx(ctx)
		record, err := tx.GetOne(`
UPDATE gallery_submissions
SET outcome = 'withdrawn', updated_at = NOW()
WHERE id = ?::uuid AND subject_kind = ? AND subject_id = ?
  AND outcome IN ('pending', 'published')
RETURNING id::text AS id, subject_kind, subject_id, asset_id::text AS asset_id,
          COALESCE(image_id::text, '') AS image_id, COALESCE((SELECT linked_image.public_id FROM gallery_images linked_image WHERE linked_image.id = image_id), '') AS image_public_id, title, description, COALESCE(source_url, '') AS source_url,
		  alt_text, COALESCE((SELECT category_id::text FROM gallery_submission_primary_categories
		    WHERE submission_id = gallery_submissions.id), '') AS primary_category_id,
		  processing_state, review_state, safety_state,
          outcome, failure_code, review_note, created_at, updated_at`, id, subject.Kind, subject.ID)
		if err != nil {
			return gerror.Wrap(err, "withdraw gallery submission")
		}
		value, err = recordAs[model.Submission](record)
		if value != nil && value.ImageID != current["image_id"].String() {
			return referencesync.ErrOwnerChanged
		}
		if err != nil || value == nil || value.ImageID == "" {
			return err
		}
		if err := lockUnusedPresentationImage(tx, value.ImageID); err != nil {
			return err
		}
		_, err = tx.Ctx(ctx).Exec(`UPDATE gallery_images SET publication_state = 'hidden', hidden_at = NOW(), updated_at = NOW() WHERE id = ?::uuid AND publication_state = 'published'`, value.ImageID)
		return gerror.Wrap(err, "hide withdrawn gallery image")
	})
	return value, err
}

// ClaimSubmissionProcessing takes a short lease without holding locks during the
// Asset call. Expired attempts cannot overwrite a newer result or a withdrawal.
func (p *PG) ClaimSubmissionProcessing(ctx context.Context, limit int) ([]model.SubmissionCheck, error) {
	var checks []model.SubmissionCheck
	err := p.db.Ctx(ctx).Raw(`
WITH claimed AS (
    SELECT id FROM gallery_submissions
    WHERE outcome = 'pending' AND preview_check_at <= now()
      AND (processing_state IN ('queued','processing')
           OR (processing_state = 'failed' AND failure_code = 'preview_generation_failed'))
    ORDER BY preview_check_at, id
    FOR UPDATE SKIP LOCKED
    LIMIT ?
)
UPDATE gallery_submissions s
SET processing_state = CASE WHEN s.processing_state='queued' THEN 'processing' ELSE s.processing_state END,
    preview_check_at = now() + interval '30 seconds',
    preview_check_attempt = preview_check_attempt + 1
FROM claimed
WHERE s.id = claimed.id
RETURNING s.id::text AS id, s.asset_id::text AS asset_id, s.preview_check_attempt`, limit).Scan(&checks)
	return checks, gerror.Wrap(err, "claim gallery preview checks")
}

func (p *PG) ApplySubmissionPreview(ctx context.Context, check model.SubmissionCheck, status model.PreviewStatus) error {
	const current = ` WHERE id=?::uuid AND asset_id=?::uuid AND preview_check_attempt=?
		AND outcome='pending' AND (processing_state='processing' OR
			(processing_state='failed' AND failure_code='preview_generation_failed'))`
	var err error
	switch status.State {
	case model.PreviewReady:
		facts := status.Facts
		if facts.Width <= 0 || facts.Height <= 0 || len(facts.ContentHash) != 64 || !strings.HasPrefix(facts.Mime, "image/") {
			return galleryerr.UpstreamFailed("asset.invalid_media_facts")
		}
		// A verified account can skip routine review, but a rendered image
		// with unknown safety still needs a moderator before publication.
		_, err = p.db.Exec(ctx, `UPDATE gallery_submissions
			SET processing_state='ready', width=?, height=?,
				safety_state=CASE WHEN safety_state='pending' THEN 'uncertain' ELSE safety_state END,
				review_state=CASE WHEN review_state='not_required' AND safety_state IN ('pending','uncertain')
					THEN 'pending' ELSE review_state END,
				exact_sha256=decode(?, 'hex'), public_rendition_ready=TRUE,
				failure_code='', updated_at=now()`+current, facts.Width, facts.Height, facts.ContentHash, check.ID, check.AssetID, check.Attempt)
	case model.PreviewProcessing, model.PreviewFailed:
		// Terminal rendering errors stay visible to reviewers. Only the status
		// is polled after that, so an operator replay can release this record.
		delay := min(int64(2)<<min(max(check.Attempt-1, 0), 3), 15)
		code := ""
		if status.State == model.PreviewFailed {
			delay = 60
			code = "preview_generation_failed"
		}
		_, err = p.db.Exec(ctx, `UPDATE gallery_submissions
			SET processing_state=?, failure_code=?, preview_check_at=now() + ? * interval '1 second',
				updated_at=CASE WHEN processing_state<>? THEN now() ELSE updated_at END`+current,
			status.State, code, delay, status.State, check.ID, check.AssetID, check.Attempt)
	case model.PreviewUnavailable:
		_, err = p.db.Exec(ctx, `UPDATE gallery_submissions
			SET processing_state='failed', outcome='failed', failure_code='asset_processing_failed', updated_at=now()`+current,
			check.ID, check.AssetID, check.Attempt)
	default:
		return galleryerr.UpstreamFailed("asset.invalid_media_facts")
	}
	return gerror.Wrap(err, "apply gallery preview status")
}

func (p *PG) SubmissionAssetID(ctx context.Context, id string) (string, error) {
	value, err := p.db.GetValue(ctx, `SELECT asset_id::text FROM gallery_submissions WHERE id = ?::uuid`, id)
	if err != nil {
		return "", gerror.Wrap(err, "get gallery submission asset")
	}
	return value.String(), nil
}
