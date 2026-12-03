package gallery

import (
	"context"
	"net/url"
	"strings"

	"github.com/yueli-official/foundation/go/classification"
	"github.com/yueli-official/foundation/go/identifier"
	"github.com/yueli-official/gallery/api/internal/galleryerr"
	"github.com/yueli-official/gallery/api/internal/model"
)

func (s *Service) Submit(ctx context.Context, subject model.Subject, input model.SubmissionInput, dailyLimit int) (*model.Submission, error) {
	if err := normalizeSubject(&subject); err != nil {
		return nil, err
	}
	input.Title = strings.TrimSpace(input.Title)
	input.Description = strings.TrimSpace(input.Description)
	input.SourceURL = strings.TrimSpace(input.SourceURL)
	input.AltText = defaultString(strings.TrimSpace(input.AltText), input.Title)
	input.PrimaryCategoryID = strings.TrimSpace(input.PrimaryCategoryID)
	if input.Title == "" {
		return nil, galleryerr.Validation("title", "title is required")
	}
	if _, err := identifier.Parse(input.AssetID); err != nil {
		return nil, galleryerr.Validation("assetId", "assetId must be a UUID")
	}
	for index, rawID := range input.CategoryIDs {
		id, parseErr := DatabaseID(rawID)
		if parseErr != nil {
			return nil, galleryerr.Validation("categoryIds", "category IDs must be UUIDs or compact UUIDs")
		}
		input.CategoryIDs[index] = id
	}
	if input.PrimaryCategoryID != "" {
		id, parseErr := DatabaseID(input.PrimaryCategoryID)
		if parseErr != nil {
			return nil, galleryerr.Validation("primaryCategoryId", "primary category must be a UUID or compact UUID")
		}
		input.PrimaryCategoryID = id
	}
	for selectionIndex := range input.Facets {
		facetID, parseErr := DatabaseID(input.Facets[selectionIndex].FacetID)
		if parseErr != nil {
			return nil, galleryerr.Validation("facets", "facet IDs must be UUIDs or compact UUIDs")
		}
		input.Facets[selectionIndex].FacetID = facetID
		for valueIndex, rawID := range input.Facets[selectionIndex].ValueIDs {
			valueID, valueErr := DatabaseID(rawID)
			if valueErr != nil {
				return nil, galleryerr.Validation("facets", "facet value IDs must be UUIDs or compact UUIDs")
			}
			input.Facets[selectionIndex].ValueIDs[valueIndex] = valueID
		}
	}
	classified, err := s.classifySubmission(ctx, input)
	if err != nil {
		return nil, err
	}
	input.Classification = classified
	if input.SourceURL != "" {
		parsed, err := url.ParseRequestURI(input.SourceURL)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return nil, galleryerr.Validation("sourceUrl", "sourceUrl must be an absolute HTTP or HTTPS URL")
		}
	}
	review := "pending"
	// Operator imports go through an explicit review/publish action. Marking
	// them not_required strands them outside the existing review state machine.
	if subject.Kind == "user" && subject.Verified {
		review = "not_required"
	}
	value, err := s.store.CreateSubmission(ctx, subject, input, review, dailyLimit)
	if err != nil {
		return nil, err
	}
	normalizeSubmission(value)
	return value, nil
}

func (s *Service) classifySubmission(ctx context.Context, input model.SubmissionInput) (model.ClassificationWrite, error) {
	catalog, err := s.classificationCatalog(ctx)
	if err != nil {
		return model.ClassificationWrite{}, err
	}
	facets := make([]classification.FacetSelection, 0, len(input.Facets))
	for _, selection := range input.Facets {
		facets = append(facets, classification.FacetSelection{
			FacetID:  selection.FacetID,
			ValueIDs: append([]string(nil), selection.ValueIDs...),
		})
	}
	preparation := catalog.Classify(classification.ClassifyRequest{
		PolicyKey:         "gallery.image.public",
		CategoryIDs:       append([]string(nil), input.CategoryIDs...),
		PrimaryCategoryID: input.PrimaryCategoryID,
		Facets:            facets,
		Tags:              append([]string(nil), input.Tags...),
	})
	factRequest := preparation.FactRequest()
	matches, freshnessToken, err := s.store.ClassificationTagMatches(ctx, factRequest.TagLookups)
	if err != nil {
		return model.ClassificationWrite{}, err
	}
	result := preparation.Complete(classification.ClassifyFacts{
		CatalogRevision: factRequest.CatalogRevision,
		RequestToken:    factRequest.RequestToken,
		FreshnessToken:  freshnessToken,
		TagMatches:      matches,
	})
	if result.Outcome != classification.OutcomeAccepted {
		return model.ClassificationWrite{}, classificationValidation(result.Diagnostics)
	}
	write := model.ClassificationWrite{
		CatalogRevision:   result.CatalogRevision,
		PrimaryCategoryID: result.Assignments.PrimaryCategoryID,
		Categories:        make([]model.CategoryAssignment, 0, len(result.Assignments.Categories)),
		Facets:            make([]model.FacetValueAssignment, 0, len(result.Assignments.Facets)),
		Tags:              make([]model.TagAssignment, 0, len(result.Assignments.Tags)),
		TagProposals:      make([]model.TagProposalInput, 0, len(result.TagProposals)),
		TagCreations:      make([]model.TagCreationInput, 0, len(result.TagCreations)),
	}
	for _, assignment := range result.Assignments.Categories {
		write.Categories = append(write.Categories, model.CategoryAssignment{CategoryID: assignment.CategoryID})
	}
	for _, assignment := range result.Assignments.Facets {
		write.Facets = append(write.Facets, model.FacetValueAssignment{FacetID: assignment.FacetID, ValueID: assignment.ValueID})
	}
	for _, assignment := range result.Assignments.Tags {
		write.Tags = append(write.Tags, model.TagAssignment{TagID: assignment.TagID})
	}
	for _, proposal := range result.TagProposals {
		write.TagProposals = append(write.TagProposals, model.TagProposalInput{
			LookupKey: proposal.LookupKey, DisplayValue: proposal.DisplayValue,
		})
	}
	for _, creation := range result.TagCreations {
		write.TagCreations = append(write.TagCreations, model.TagCreationInput{
			LookupKey: creation.LookupKey, DisplayValue: creation.DisplayValue,
		})
	}
	return write, nil
}

func MySubmissionQuery(page, size int, outcome, processingState, reviewState string) model.MySubmissionQuery {
	return model.MySubmissionQuery{
		Page: bounded(page, 1, 100000, 1), PageSize: bounded(size, 10, 60, 20),
		Outcome: strings.TrimSpace(outcome), ProcessingState: strings.TrimSpace(processingState), ReviewState: strings.TrimSpace(reviewState),
	}
}

func (s *Service) MySubmissions(ctx context.Context, subject model.Subject, query model.MySubmissionQuery) ([]model.Submission, int, error) {
	if err := normalizeSubject(&subject); err != nil {
		return nil, 0, err
	}
	query = MySubmissionQuery(query.Page, query.PageSize, query.Outcome, query.ProcessingState, query.ReviewState)
	if query.Outcome != "" && !oneOf(query.Outcome, "pending", "published", "duplicate", "rejected", "withdrawn", "failed") {
		return nil, 0, galleryerr.Validation("outcome", "unsupported submission outcome")
	}
	if query.ProcessingState != "" && !oneOf(query.ProcessingState, "queued", "processing", "ready", "failed") {
		return nil, 0, galleryerr.Validation("processingState", "unsupported processing state")
	}
	if query.ReviewState != "" && !oneOf(query.ReviewState, "not_required", "pending", "approved", "rejected") {
		return nil, 0, galleryerr.Validation("reviewState", "unsupported review state")
	}
	values, total, err := s.store.MySubmissions(ctx, subject, query)
	if values == nil {
		values = []model.Submission{}
	}
	for index := range values {
		normalizeSubmission(&values[index])
	}
	return values, total, err
}

func (s *Service) Withdraw(ctx context.Context, subject model.Subject, rawID string) (*model.Submission, error) {
	if err := normalizeSubject(&subject); err != nil {
		return nil, err
	}
	id, err := DatabaseID(rawID)
	if err != nil {
		return nil, galleryerr.NotFound("submission", rawID)
	}
	value, err := s.store.WithdrawSubmission(ctx, subject, id)
	if err != nil {
		return nil, err
	}
	if value == nil {
		return nil, galleryerr.InvalidState("submission", "not_withdrawable")
	}
	normalizeSubmission(value)
	return value, nil
}
