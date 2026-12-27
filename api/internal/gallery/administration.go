package gallery

import (
	"context"
	"math"
	"strings"
	"time"

	"github.com/yueli-official/gallery/api/internal/galleryerr"
	"github.com/yueli-official/gallery/api/internal/model"
)

func (s *Service) AdminOverview(ctx context.Context, days int) (*model.AdminOverview, error) {
	days = bounded(days, 7, 30, 14)
	value, err := s.store.AdminOverview(ctx, days)
	if err != nil {
		return nil, err
	}
	value.Days = days
	if value.Series == nil {
		value.Series = []model.AdminTrafficPoint{}
	}
	if value.TopImages == nil {
		value.TopImages = []model.AdminTrafficImage{}
	}
	for index := range value.TopImages {
		value.TopImages[index].ID = PublicID(value.TopImages[index].ID)
	}
	return value, nil
}

func (s *Service) AdminImages(ctx context.Context, query model.AdminImageQuery) (*model.AdminImagePage, error) {
	query.Search = strings.TrimSpace(query.Search)
	query.SortBy = defaultString(strings.TrimSpace(query.SortBy), "createdAt")
	query.SortOrder = defaultString(strings.TrimSpace(query.SortOrder), "desc")
	query.Page, query.PageSize = bounded(query.Page, 1, 100000, 1), bounded(query.PageSize, 12, 60, 24)
	if !oneOf(query.SortBy, "createdAt", "updatedAt", "title", "views") {
		return nil, galleryerr.Validation("sortBy", "unsupported admin image sort field")
	}
	if !oneOf(query.SortOrder, "asc", "desc") {
		return nil, galleryerr.Validation("sortOrder", "sort order must be asc or desc")
	}
	if !oneOf(query.AnnotationStatus, "", "unmarked", "review", "marked", "edited") {
		return nil, galleryerr.Validation("annotationStatus", "invalid annotation state")
	}
	query.ProcessingState = strings.TrimSpace(query.ProcessingState)
	query.ReviewState = strings.TrimSpace(query.ReviewState)
	query.PublicationState = strings.TrimSpace(query.PublicationState)
	query.SafetyState = strings.TrimSpace(query.SafetyState)
	var err error
	if query.CategoryID != "" {
		query.CategoryID, err = DatabaseID(query.CategoryID)
		if err != nil {
			return nil, galleryerr.Validation("categoryId", "category must be a UUID or compact UUID")
		}
	}
	if query.FacetValueID != "" {
		query.FacetValueID, err = DatabaseID(query.FacetValueID)
		if err != nil {
			return nil, galleryerr.Validation("facetValueId", "facet value must be a UUID or compact UUID")
		}
	}
	if query.ProcessingState != "" && !oneOf(query.ProcessingState, "queued", "processing", "ready", "failed") {
		return nil, galleryerr.Validation("processingState", "unsupported processing state")
	}
	if query.ReviewState != "" && !oneOf(query.ReviewState, "not_required", "pending", "approved", "rejected") {
		return nil, galleryerr.Validation("reviewState", "unsupported review state")
	}
	if query.PublicationState != "" && !oneOf(query.PublicationState, "draft", "published", "hidden", "deleted") {
		return nil, galleryerr.Validation("publicationState", "unsupported publication state")
	}
	if query.SafetyState != "" && !oneOf(query.SafetyState, "pending", "safe", "uncertain", "blocked", "unavailable") {
		return nil, galleryerr.Validation("safetyState", "unsupported safety state")
	}
	values, total, err := s.store.AdminImages(ctx, query)
	if err != nil {
		return nil, err
	}
	if values == nil {
		values = []model.AdminImage{}
	}
	for index := range values {
		normalizeAdminImage(&values[index])
	}
	mediaTargets := make([]mediaTarget, 0, len(values))
	for i := range values {
		mediaTargets = append(mediaTargets, mediaTarget{values[i].AssetID, &values[i].Delivery})
	}
	if err := s.prepareMedia(ctx, mediaTargets); err != nil {
		return nil, err
	}
	pages := 0
	if total > 0 {
		pages = int(math.Ceil(float64(total) / float64(query.PageSize)))
	}
	counts, err := s.store.AdminImageCounts(ctx)
	if err != nil {
		return nil, err
	}
	if counts == nil {
		counts = map[string]int{}
	}
	return &model.AdminImagePage{Items: values, Page: query.Page, PageSize: query.PageSize, Total: total, TotalPages: pages, Counts: counts}, nil
}

func (s *Service) AdminImage(ctx context.Context, rawID string) (*model.AdminImage, error) {
	id, err := DatabaseID(rawID)
	if err != nil {
		return nil, galleryerr.NotFound("image", rawID)
	}
	value, err := s.store.AdminImage(ctx, id)
	if err != nil {
		return nil, err
	}
	if value == nil {
		return nil, galleryerr.NotFound("image", rawID)
	}
	normalizeAdminImage(value)
	if err := s.prepareMedia(ctx, []mediaTarget{{value.AssetID, &value.Delivery}}); err != nil {
		return nil, err
	}
	return value, nil
}

func (s *Service) UpdateAdminImage(ctx context.Context, rawID string, input model.AdminImageUpdateInput) (*model.AdminImage, error) {
	input.MetadataCaseID, input.MetadataCaseVersion, input.MetadataCaseNote = "", "", ""
	id, err := DatabaseID(rawID)
	if err != nil {
		return nil, galleryerr.NotFound("image", rawID)
	}
	if err := s.normalizeAdminImageUpdate(ctx, &input); err != nil {
		return nil, err
	}
	input.PublicationReady = false
	if input.PublicationState != "" {
		if !oneOf(input.PublicationState, "published", "hidden") {
			return nil, galleryerr.Validation("publicationState", "choose published or hidden")
		}
		if strings.TrimSpace(input.Operator) == "" {
			return nil, galleryerr.Forbidden()
		}
		current, err := s.store.AdminImage(ctx, id)
		if err != nil {
			return nil, err
		}
		if current == nil {
			return nil, galleryerr.NotFound("image", rawID)
		}
		expected, _ := time.Parse(time.RFC3339Nano, input.ExpectedUpdatedAt)
		if current.UpdatedAt == nil || !current.UpdatedAt.Equal(expected) {
			return nil, galleryerr.Conflict("image_version")
		}
		if current.PublicationState == "deleted" {
			return nil, galleryerr.InvalidState("image", "deleted")
		}
		if input.PublicationState == "published" {
			if current.ProcessingState != "ready" || !oneOf(current.ReviewState, "approved", "not_required") || current.SafetyState != "safe" {
				return nil, galleryerr.InvalidState("image", "not_publishable")
			}
			if !current.PublicRenditionReady {
				if s.assets == nil {
					return nil, galleryerr.InvalidState("image", "public_rendition_unavailable")
				}
			}
		}
	}
	value, err := s.store.UpdateAdminImage(ctx, id, input)
	if value != nil {
		normalizeAdminImage(value)
		if err := s.prepareMedia(ctx, []mediaTarget{{value.AssetID, &value.Delivery}}); err != nil {
			return nil, err
		}
	}
	return value, err
}

func (s *Service) DeleteAdminImage(ctx context.Context, operator, rawID string, input model.AdminImageDeleteInput) error {
	operator = strings.TrimSpace(operator)
	if operator == "" {
		return galleryerr.Forbidden()
	}
	id, err := DatabaseID(rawID)
	if err != nil {
		return galleryerr.NotFound("image", rawID)
	}
	input.ExpectedUpdatedAt = strings.TrimSpace(input.ExpectedUpdatedAt)
	if input.ExpectedUpdatedAt == "" {
		return galleryerr.Validation("expectedUpdatedAt", "expected update time is required")
	}
	return s.store.DeleteAdminImage(ctx, operator, id, input.ExpectedUpdatedAt)
}

func normalizeAdminImage(value *model.AdminImage) {
	value.ID = PublicID(value.ID)
	value.PrimaryCategoryID = PublicID(value.PrimaryCategoryID)
	value.Metrics = model.Metrics{Views: value.ViewCount, Favorites: value.FavoriteCount}
	for index := range value.Facets {
		value.Facets[index].FacetID = PublicID(value.Facets[index].FacetID)
		value.Facets[index].ValueID = PublicID(value.Facets[index].ValueID)
	}
	for index := range value.Tags {
		value.Tags[index].ID = PublicID(value.Tags[index].ID)
	}
}

func (s *Service) BulkHideImages(ctx context.Context, operator string, input model.BulkImageHideInput) []model.BulkImageActionResult {
	reason := strings.TrimSpace(input.Reason)
	results := make([]model.BulkImageActionResult, 0, len(input.ImageIDs))
	seen := map[string]struct{}{}
	for _, rawID := range input.ImageIDs {
		publicID := strings.TrimSpace(rawID)
		if _, duplicate := seen[publicID]; duplicate {
			continue
		}
		seen[publicID] = struct{}{}
		result := model.BulkImageActionResult{ImageID: publicID}
		if reason == "" {
			result.Cause = galleryerr.Validation("reason", "required")
		} else if err := s.HideImage(ctx, operator, publicID, reason); err != nil {
			result.Cause = err
		} else {
			result.Success = true
		}
		results = append(results, result)
	}
	return results
}

func (s *Service) BulkImages(ctx context.Context, operator string, input model.BulkImageActionInput) []model.BulkImageActionResult {
	input.Action = strings.TrimSpace(input.Action)
	input.Reason = strings.TrimSpace(input.Reason)
	categoryID := ""
	categoryInvalid := false
	if input.Action == "set_primary_category" {
		var err error
		categoryID, err = DatabaseID(input.PrimaryCategoryID)
		categoryInvalid = err != nil
	}
	results := make([]model.BulkImageActionResult, 0, min(len(input.ImageIDs), 60))
	seen := map[string]struct{}{}
	for _, rawID := range input.ImageIDs {
		if len(results) >= 60 {
			break
		}
		publicID := strings.TrimSpace(rawID)
		if _, duplicate := seen[publicID]; duplicate {
			continue
		}
		seen[publicID] = struct{}{}
		result := model.BulkImageActionResult{ImageID: publicID}
		switch {
		case input.Action == "publish":
			id, err := DatabaseID(publicID)
			if err != nil {
				result.Cause = galleryerr.NotFound("image", publicID)
				break
			}
			current, err := s.store.AdminImage(ctx, id)
			if err != nil {
				result.Cause = err
				break
			}
			if current == nil {
				result.Cause = galleryerr.NotFound("image", publicID)
				break
			}
			if current.UpdatedAt == nil {
				result.Cause = galleryerr.Conflict("image_version")
				break
			}
			_, result.Cause = s.UpdateAdminImage(ctx, publicID, model.AdminImageUpdateInput{
				ExpectedUpdatedAt: current.UpdatedAt.Format(time.RFC3339Nano), Title: current.Title,
				Description: current.Description, AltText: current.AltText, SourceURL: current.SourceURL,
				PublicationState: "published", Operator: operator,
			})
			result.Success = result.Cause == nil
		case input.Action == "hide" && input.Reason == "":
			result.Cause = galleryerr.Validation("reason", "required")
		case input.Action == "hide":
			if err := s.HideImage(ctx, operator, publicID, input.Reason); err != nil {
				result.Cause = err
			} else {
				result.Success = true
			}
		case input.Action == "set_primary_category" && categoryInvalid:
			result.Cause = galleryerr.Validation("primaryCategoryId", "required")
		case input.Action == "set_primary_category":
			imageID, err := DatabaseID(publicID)
			if err != nil {
				result.Cause = galleryerr.NotFound("image", publicID)
			} else if err := s.store.SetImagePrimaryCategory(ctx, imageID, categoryID); err != nil {
				result.Cause = err
			} else {
				result.Success = true
			}
		default:
			result.Cause = galleryerr.Validation("action", "unsupported")
		}
		results = append(results, result)
	}
	return results
}

func (s *Service) ReviewQueue(ctx context.Context, query model.AdminSubmissionQuery) (*model.AdminSubmissionPage, error) {
	query.Search = strings.TrimSpace(query.Search)
	query.SortBy = defaultString(strings.TrimSpace(query.SortBy), "createdAt")
	query.SortOrder = defaultString(strings.TrimSpace(query.SortOrder), "asc")
	query.Page, query.PageSize = bounded(query.Page, 1, 100000, 1), bounded(query.PageSize, 10, 60, 20)
	if !oneOf(query.SortBy, "createdAt", "updatedAt", "title") {
		return nil, galleryerr.Validation("sortBy", "unsupported submission sort field")
	}
	if !oneOf(query.SortOrder, "asc", "desc") {
		return nil, galleryerr.Validation("sortOrder", "sort order must be asc or desc")
	}
	query.ProcessingState = strings.TrimSpace(query.ProcessingState)
	query.ReviewState = strings.TrimSpace(query.ReviewState)
	query.SafetyState = strings.TrimSpace(query.SafetyState)
	query.Outcome = strings.TrimSpace(query.Outcome)
	if query.ProcessingState != "" && !oneOf(query.ProcessingState, "queued", "processing", "ready", "failed") {
		return nil, galleryerr.Validation("processingState", "unsupported processing state")
	}
	if query.ReviewState != "" && !oneOf(query.ReviewState, "not_required", "pending", "approved", "rejected") {
		return nil, galleryerr.Validation("reviewState", "unsupported review state")
	}
	if query.SafetyState != "" && !oneOf(query.SafetyState, "pending", "safe", "uncertain", "blocked", "unavailable") {
		return nil, galleryerr.Validation("safetyState", "unsupported safety state")
	}
	if query.Outcome != "" && !oneOf(query.Outcome, "pending", "published", "duplicate", "rejected", "withdrawn", "failed") {
		return nil, galleryerr.Validation("outcome", "unsupported submission outcome")
	}
	values, total, err := s.store.ReviewQueue(ctx, query)
	if values == nil {
		values = []model.Submission{}
	}
	for index := range values {
		normalizeSubmission(&values[index])
	}
	if err != nil {
		return nil, err
	}
	pages := 0
	if total > 0 {
		pages = int(math.Ceil(float64(total) / float64(query.PageSize)))
	}
	return &model.AdminSubmissionPage{Items: values, Page: query.Page, PageSize: query.PageSize, Total: total, TotalPages: pages}, nil
}

func (s *Service) ReviewSubmission(ctx context.Context, operator, rawID string, input model.SubmissionReviewInput) (*model.Submission, error) {
	id, err := DatabaseID(rawID)
	if err != nil {
		return nil, galleryerr.NotFound("submission", rawID)
	}
	input.Decision = strings.TrimSpace(input.Decision)
	input.Note = strings.TrimSpace(input.Note)
	if !oneOf(input.Decision, "approve", "reject") {
		return nil, galleryerr.Validation("decision", "decision must be approve or reject")
	}
	if input.Decision == "reject" && input.Note == "" {
		return nil, galleryerr.Validation("note", "a rejection note is required")
	}
	value, err := s.store.ReviewSubmission(ctx, strings.TrimSpace(operator), id, input)
	if err != nil {
		return nil, err
	}
	if value == nil {
		return nil, galleryerr.InvalidState("submission", "not_reviewable")
	}
	normalizeSubmission(value)
	return value, nil
}

func (s *Service) BulkReviewSubmissions(ctx context.Context, operator string, input model.BulkSubmissionReviewInput) ([]model.BulkSubmissionReviewResult, error) {
	if len(input.SubmissionIDs) == 0 {
		return nil, galleryerr.Validation("submissionIds", "at least one submission is required")
	}
	if len(input.SubmissionIDs) > 60 {
		return nil, galleryerr.Validation("submissionIds", "at most 60 submissions can be reviewed at once")
	}
	input.Decision = strings.TrimSpace(input.Decision)
	input.Note = strings.TrimSpace(input.Note)
	if !oneOf(input.Decision, "approve", "reject") {
		return nil, galleryerr.Validation("decision", "decision must be approve or reject")
	}
	if input.Decision == "reject" && input.Note == "" {
		return nil, galleryerr.Validation("note", "a rejection note is required")
	}

	results := make([]model.BulkSubmissionReviewResult, 0, len(input.SubmissionIDs))
	seen := make(map[string]struct{}, len(input.SubmissionIDs))
	for _, rawID := range input.SubmissionIDs {
		rawID = strings.TrimSpace(rawID)
		if rawID == "" {
			continue
		}
		if _, exists := seen[rawID]; exists {
			continue
		}
		seen[rawID] = struct{}{}
		result := model.BulkSubmissionReviewResult{SubmissionID: rawID}
		if _, err := s.ReviewSubmission(ctx, operator, rawID, model.SubmissionReviewInput{
			Decision: input.Decision,
			Note:     input.Note,
		}); err != nil {
			result.Cause = err
		} else {
			result.Success = true
		}
		results = append(results, result)
	}
	if len(results) == 0 {
		return nil, galleryerr.Validation("submissionIds", "at least one valid submission is required")
	}
	return results, nil
}

func (s *Service) HideImage(ctx context.Context, operator, rawID, reason string) error {
	id, err := DatabaseID(rawID)
	if err != nil {
		return galleryerr.NotFound("image", rawID)
	}
	return s.store.HideImage(ctx, strings.TrimSpace(operator), id, strings.TrimSpace(reason))
}

func (s *Service) Cases(ctx context.Context, query model.AdminCaseQuery) (*model.AdminCasePage, error) {
	query.Search = strings.TrimSpace(query.Search)
	query.SortBy = defaultString(strings.TrimSpace(query.SortBy), "createdAt")
	query.SortOrder = defaultString(strings.TrimSpace(query.SortOrder), "asc")
	query.Status = defaultString(strings.TrimSpace(query.Status), "open")
	query.Kind = strings.TrimSpace(query.Kind)
	query.Page, query.PageSize = bounded(query.Page, 1, 100000, 1), bounded(query.PageSize, 10, 60, 20)
	if !oneOf(query.SortBy, "createdAt", "updatedAt", "kind", "status") {
		return nil, galleryerr.Validation("sortBy", "unsupported case sort field")
	}
	if !oneOf(query.SortOrder, "asc", "desc") {
		return nil, galleryerr.Validation("sortOrder", "sort order must be asc or desc")
	}
	if query.Status != "all" && !oneOf(query.Status, "open", "reviewing", "resolved", "dismissed") {
		return nil, galleryerr.Validation("status", "unsupported case status")
	}
	if query.Kind != "" && !oneOf(query.Kind, "report", "source_correction", "metadata_correction", "safety_uncertain", "near_duplicate", "takedown") {
		return nil, galleryerr.Validation("kind", "unsupported case kind")
	}
	values, total, err := s.store.Cases(ctx, query)
	if values == nil {
		values = []model.Case{}
	}
	for index := range values {
		if normalizeErr := normalizeCase(&values[index]); normalizeErr != nil {
			return nil, normalizeErr
		}
	}
	if err != nil {
		return nil, err
	}
	pages := 0
	if total > 0 {
		pages = int(math.Ceil(float64(total) / float64(query.PageSize)))
	}
	return &model.AdminCasePage{Items: values, Page: query.Page, PageSize: query.PageSize, Total: total, TotalPages: pages}, nil
}

func (s *Service) ResolveCase(ctx context.Context, operator, rawID string, input model.CaseResolutionInput) (*model.Case, error) {
	id, err := DatabaseID(rawID)
	if err != nil {
		return nil, galleryerr.NotFound("case", rawID)
	}
	input.Status = strings.TrimSpace(input.Status)
	input.Note = strings.TrimSpace(input.Note)
	input.ExpectedUpdatedAt = strings.TrimSpace(input.ExpectedUpdatedAt)
	if !oneOf(input.Status, "reviewing", "resolved", "dismissed") {
		return nil, galleryerr.Validation("status", "case status must be reviewing, resolved or dismissed")
	}
	if oneOf(input.Status, "resolved", "dismissed") && input.Note == "" {
		return nil, galleryerr.Validation("note", "a resolution note is required")
	}
	if _, parseErr := time.Parse(time.RFC3339Nano, input.ExpectedUpdatedAt); parseErr != nil {
		return nil, galleryerr.Validation("expectedUpdatedAt", "a current RFC3339 timestamp is required")
	}
	if input.ApplyMetadata {
		return s.applyMetadataCorrection(ctx, strings.TrimSpace(operator), id, input)
	}
	value, err := s.store.ResolveCase(ctx, strings.TrimSpace(operator), id, input)
	if err != nil {
		return nil, err
	}
	if value == nil {
		return nil, galleryerr.InvalidState("case", "not_open")
	}
	if err := normalizeCase(value); err != nil {
		return nil, err
	}
	return value, nil
}
