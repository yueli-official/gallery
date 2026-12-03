package gallery

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/yueli-official/foundation/go/classification"
	"github.com/yueli-official/gallery/api/internal/galleryerr"
	"github.com/yueli-official/gallery/api/internal/model"
)

func (s *Service) classificationCatalog(ctx context.Context) (*classification.Catalog, error) {
	s.catalogMu.Lock()
	defer s.catalogMu.Unlock()

	now := s.clock()
	if s.catalog != nil && now.Sub(s.catalogCheckedAt) < 30*time.Second {
		return s.catalog, nil
	}
	revision, err := s.store.ClassificationRevision(ctx)
	if err != nil {
		return nil, err
	}
	if s.catalog != nil && revision == s.catalogRevision {
		s.catalogCheckedAt = now
		return s.catalog, nil
	}
	snapshot, err := s.store.ClassificationSnapshot(ctx)
	if err != nil {
		return nil, err
	}
	if snapshot.Revision != revision {
		return nil, galleryerr.NotInitialized("classification_revision")
	}
	compiled := classification.Compile(snapshot)
	if compiled.Outcome != classification.OutcomeAccepted || compiled.Catalog == nil {
		return nil, galleryerr.NotInitialized("classification_catalog")
	}
	s.catalog = compiled.Catalog
	s.catalogRevision = compiled.CatalogRevision
	s.catalogCheckedAt = now
	return s.catalog, nil
}

func (s *Service) PreviewClassificationGovernance(ctx context.Context, input model.ClassificationGovernancePreviewInput) (*model.ClassificationGovernancePreview, error) {
	_, result, err := s.prepareClassificationGovernance(ctx, input.Command)
	if err != nil {
		return nil, err
	}
	return governancePreview(result), nil
}

func (s *Service) ClassificationCatalog(ctx context.Context) (*model.ClassificationCatalog, error) {
	visuals, err := s.classificationVisuals(ctx)
	if err != nil {
		return nil, err
	}
	snapshot, err := s.store.ClassificationSnapshot(ctx)
	if err != nil {
		return nil, err
	}
	result := &model.ClassificationCatalog{
		Revision: snapshot.Revision, Categories: make([]model.ClassificationCatalogNode, 0, len(snapshot.Categories)),
		Facets: make([]model.ClassificationCatalogFacet, 0, len(snapshot.Facets)),
	}
	for _, category := range snapshot.Categories {
		result.Categories = append(result.Categories, classificationCatalogNode(
			category.ID, category.ParentID, category.Slug, category.Name, category.Status,
			category.EditorialPosition, category.ReplacementID,
		))
	}
	valuesByFacet := make(map[string][]model.ClassificationCatalogNode, len(snapshot.Facets))
	for _, value := range snapshot.FacetValues {
		valuesByFacet[value.FacetID] = append(valuesByFacet[value.FacetID], classificationCatalogNode(
			value.ID, value.ParentID, value.Slug, value.Name, value.Status,
			value.EditorialPosition, value.ReplacementID,
		))
	}
	for _, facet := range snapshot.Facets {
		values := valuesByFacet[facet.ID]
		if values == nil {
			values = []model.ClassificationCatalogNode{}
		}
		result.Facets = append(result.Facets, model.ClassificationCatalogFacet{
			ID: facet.ID, Slug: facet.Slug, Name: facet.Name, Status: string(facet.Status),
			EditorialPosition: facet.EditorialPosition, ReplacementID: facet.ReplacementID, Values: values,
		})
	}
	for i := range result.Categories {
		item := &result.Categories[i]
		item.Visual = visuals["category:"+PublicID(item.ID)]
	}
	for i := range result.Facets {
		item := &result.Facets[i]
		item.Visual = visuals["facet:"+PublicID(item.ID)]
		for j := range item.Values {
			item.Values[j].Visual = visuals["facet_value:"+PublicID(item.Values[j].ID)]
		}
	}
	return result, nil
}

func (s *Service) CreateClassificationIdentity(ctx context.Context, operator string, input model.ClassificationIdentityCreateInput) (*model.ClassificationIdentityCreateResult, error) {
	operator = strings.TrimSpace(operator)
	if operator == "" {
		return nil, galleryerr.Forbidden()
	}
	creationStore, ok := s.store.(ClassificationCreationStore)
	if !ok {
		return nil, galleryerr.NotInitialized("classification_creation")
	}
	input.Kind = strings.TrimSpace(input.Kind)
	input.Name = strings.TrimSpace(input.Name)
	input.Slug = strings.ToLower(strings.TrimSpace(input.Slug))
	if !oneOf(input.Kind, "category", "facet", "facet_value", "tag") {
		return nil, galleryerr.Validation("kind", "unsupported classification identity kind")
	}
	if input.Name == "" || len([]rune(input.Name)) > 80 {
		return nil, galleryerr.Validation("name", "name is required and must be at most 80 characters")
	}
	if input.Slug == "" || len([]rune(input.Slug)) > 80 || strings.ContainsAny(input.Slug, " /?#") {
		return nil, galleryerr.Validation("slug", "a URL-safe slug is required and must be at most 80 characters")
	}
	var err error
	if input.ParentID, err = governanceDatabaseID("parentId", input.ParentID, true); err != nil {
		return nil, err
	}
	if input.FacetID, err = governanceDatabaseID("facetId", input.FacetID, input.Kind != "facet_value"); err != nil {
		return nil, err
	}
	if input.Kind == "facet" && (input.ParentID != "" || input.FacetID != "") {
		return nil, galleryerr.Validation("classification", "a facet cannot have a parent or owning facet")
	}
	if input.Kind == "category" && input.FacetID != "" {
		return nil, galleryerr.Validation("facetId", "a category cannot belong to a facet")
	}
	if input.Kind == "tag" && (input.ParentID != "" || input.FacetID != "") {
		return nil, galleryerr.Validation("classification", "a tag cannot have a parent or owning facet")
	}
	if err := s.validateClassificationVisual(ctx, input.Visual); err != nil {
		return nil, err
	}
	result, err := creationStore.CreateClassificationIdentity(ctx, operator, input)
	if err != nil {
		return nil, err
	}
	s.invalidateClassificationCatalog()
	result.ID = PublicID(result.ID)
	return result, nil
}

func (s *Service) UpdateClassificationIdentity(ctx context.Context, operator, rawID string, input model.ClassificationIdentityUpdateInput) (*model.ClassificationIdentityCreateResult, error) {
	operator = strings.TrimSpace(operator)
	if operator == "" {
		return nil, galleryerr.Forbidden()
	}
	updateStore, ok := s.store.(ClassificationUpdateStore)
	if !ok {
		return nil, galleryerr.NotInitialized("classification_update")
	}
	id, err := DatabaseID(rawID)
	if err != nil {
		return nil, galleryerr.Validation("identityId", "identity ID must be a UUID or compact UUID")
	}
	input.Kind = strings.TrimSpace(input.Kind)
	input.Name = strings.TrimSpace(input.Name)
	input.Slug = strings.ToLower(strings.TrimSpace(input.Slug))
	if !oneOf(input.Kind, "category", "facet", "facet_value", "tag") {
		return nil, galleryerr.Validation("kind", "unsupported classification identity kind")
	}
	if input.Name == "" || len([]rune(input.Name)) > 80 {
		return nil, galleryerr.Validation("name", "name is required and must be at most 80 characters")
	}
	if input.Slug == "" || len([]rune(input.Slug)) > 80 || strings.ContainsAny(input.Slug, " /?#") {
		return nil, galleryerr.Validation("slug", "a URL-safe slug is required and must be at most 80 characters")
	}
	if err := s.validateClassificationVisual(ctx, input.Visual); err != nil {
		return nil, err
	}
	result, err := updateStore.UpdateClassificationIdentity(ctx, operator, id, input)
	if err != nil {
		return nil, err
	}
	s.invalidateClassificationCatalog()
	result.ID = PublicID(result.ID)
	return result, nil
}

func (s *Service) ClassificationTags(ctx context.Context, cursor string, size int) (*model.ClassificationTagPage, error) {
	parsed, err := decodeClassificationTagCursor(cursor)
	if err != nil {
		return nil, galleryerr.Validation("cursor", "cursor is invalid")
	}
	size = bounded(size, 1, 100, 50)
	items, hasMore, err := s.store.ClassificationTags(ctx, parsed, size)
	if err != nil {
		return nil, err
	}
	page := &model.ClassificationTagPage{Items: items}
	if page.Items == nil {
		page.Items = []model.ClassificationTag{}
	}
	if hasMore && len(items) > 0 {
		page.NextCursor, err = encodeClassificationTagCursor(model.ClassificationTagCursor{
			Name: items[len(items)-1].Name,
			ID:   items[len(items)-1].ID,
		})
		if err != nil {
			return nil, err
		}
	}
	for index := range page.Items {
		page.Items[index].ID = PublicID(page.Items[index].ID)
		page.Items[index].ReplacementID = PublicID(page.Items[index].ReplacementID)
	}
	visuals, err := s.classificationVisuals(ctx)
	if err != nil {
		return nil, err
	}
	for i := range page.Items {
		page.Items[i].Visual = visuals["tag:"+page.Items[i].ID]
	}
	return page, nil
}

func (s *Service) ClassificationTagProposals(ctx context.Context, status string, page, size int) ([]model.ClassificationTagProposal, int, error) {
	status = defaultString(strings.TrimSpace(status), "pending")
	if !oneOf(status, "pending", "approved", "rejected") {
		return nil, 0, galleryerr.Validation("status", "unsupported tag proposal status")
	}
	page = bounded(page, 1, 100000, 1)
	size = bounded(size, 1, 100, 30)
	values, total, err := s.store.ClassificationTagProposals(ctx, status, page, size)
	if values == nil {
		values = []model.ClassificationTagProposal{}
	}
	for i := range values {
		publicTagProposal(&values[i])
	}
	return values, total, err
}

func (s *Service) ReviewClassificationTagProposal(ctx context.Context, operator, rawID string, input model.ClassificationTagProposalReviewInput) (*model.ClassificationTagProposal, error) {
	operator = strings.TrimSpace(operator)
	if operator == "" {
		return nil, galleryerr.Forbidden()
	}
	id, err := DatabaseID(rawID)
	if err != nil {
		return nil, galleryerr.Validation("proposalId", "proposal ID must be a UUID or compact UUID")
	}
	input.Decision = strings.TrimSpace(input.Decision)
	if !oneOf(input.Decision, "approve", "reject") {
		return nil, galleryerr.Validation("decision", "decision must be approve or reject")
	}
	if input.TargetTagID = strings.TrimSpace(input.TargetTagID); input.TargetTagID != "" {
		input.TargetTagID, err = DatabaseID(input.TargetTagID)
		if err != nil {
			return nil, galleryerr.Validation("targetTagId", "target tag ID must be a UUID or compact UUID")
		}
	}
	value, catalogChanged, err := s.store.ReviewClassificationTagProposal(ctx, operator, id, input)
	if err != nil {
		return nil, err
	}
	if value == nil {
		return nil, galleryerr.NotFound("tag_proposal", rawID)
	}
	if catalogChanged {
		s.invalidateClassificationCatalog()
	}
	publicTagProposal(value)
	return value, nil
}

type classificationTagCursorEnvelope struct {
	Name string `json:"n"`
	ID   string `json:"i"`
}

func decodeClassificationTagCursor(raw string) (model.ClassificationTagCursor, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return model.ClassificationTagCursor{}, nil
	}
	if len(raw) > 2048 {
		return model.ClassificationTagCursor{}, fmt.Errorf("classification tag cursor is too long")
	}
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return model.ClassificationTagCursor{}, err
	}
	var envelope classificationTagCursorEnvelope
	if err := json.Unmarshal(decoded, &envelope); err != nil {
		return model.ClassificationTagCursor{}, err
	}
	if strings.TrimSpace(envelope.Name) == "" {
		return model.ClassificationTagCursor{}, fmt.Errorf("classification tag cursor name is empty")
	}
	id, err := DatabaseID(envelope.ID)
	if err != nil {
		return model.ClassificationTagCursor{}, err
	}
	return model.ClassificationTagCursor{Name: envelope.Name, ID: id}, nil
}

func encodeClassificationTagCursor(cursor model.ClassificationTagCursor) (string, error) {
	encoded, err := json.Marshal(classificationTagCursorEnvelope{Name: cursor.Name, ID: cursor.ID})
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(encoded), nil
}

func classificationCatalogNode(id, parentID, slug, name string, status classification.Status, position *int, replacementID string) model.ClassificationCatalogNode {
	return model.ClassificationCatalogNode{
		ID: id, ParentID: parentID, Slug: slug, Name: name, Status: string(status),
		EditorialPosition: position, ReplacementID: replacementID,
	}
}

func (s *Service) ExecuteClassificationGovernance(ctx context.Context, operator string, input model.ClassificationGovernanceExecuteInput) (*model.ClassificationGovernanceExecution, error) {
	operator = strings.TrimSpace(operator)
	if operator == "" {
		return nil, galleryerr.Forbidden()
	}
	factRequest, result, err := s.prepareClassificationGovernance(ctx, input.Command)
	if err != nil {
		return nil, err
	}
	if result.Outcome != classification.OutcomePlanned {
		return nil, classificationValidation(result.Diagnostics)
	}
	if input.ExpectedCatalogRevision == 0 || strings.TrimSpace(input.ExpectedRequestToken) == "" ||
		(len(factRequest.Impacts) != 0 && strings.TrimSpace(input.ExpectedImpactToken) == "") {
		return nil, galleryerr.Validation("governance", "a governance preview envelope is required")
	}
	if input.ExpectedCatalogRevision != result.Plan.ExpectedCatalogRevision ||
		strings.TrimSpace(input.ExpectedRequestToken) != result.Plan.ExpectedRequestToken ||
		strings.TrimSpace(input.ExpectedImpactToken) != result.Plan.ExpectedImpactToken {
		return nil, galleryerr.Conflict("classification_governance")
	}
	revision, err := s.store.ExecuteClassificationGovernance(ctx, operator, factRequest, result.Plan)
	if err != nil {
		return nil, err
	}
	s.invalidateClassificationCatalog()
	return &model.ClassificationGovernanceExecution{Applied: true, CatalogRevision: revision}, nil
}

func (s *Service) prepareClassificationGovernance(ctx context.Context, command model.ClassificationGovernanceCommand) (classification.GovernFactRequest, classification.GovernResult, error) {
	normalized, err := normalizeGovernanceCommand(command)
	if err != nil {
		return classification.GovernFactRequest{}, classification.GovernResult{}, err
	}
	catalog, err := s.classificationCatalog(ctx)
	if err != nil {
		return classification.GovernFactRequest{}, classification.GovernResult{}, err
	}
	preparation := catalog.Govern(classification.GovernRequest{
		PolicyKey: "gallery.image.public",
		Command:   normalized,
	})
	factRequest := preparation.FactRequest()
	impacts, freshnessToken, err := s.store.ClassificationGovernanceImpacts(ctx, factRequest.Impacts)
	if err != nil {
		return classification.GovernFactRequest{}, classification.GovernResult{}, err
	}
	result := preparation.Complete(classification.GovernFacts{
		CatalogRevision: factRequest.CatalogRevision,
		RequestToken:    factRequest.RequestToken,
		FreshnessToken:  freshnessToken,
		Impacts:         impacts,
	})
	return factRequest, result, nil
}

func normalizeGovernanceCommand(input model.ClassificationGovernanceCommand) (classification.GovernCommand, error) {
	command := classification.GovernCommand{
		Operation:        classification.GovernOperation(strings.TrimSpace(input.Operation)),
		Kind:             classification.GovernIdentityKind(strings.TrimSpace(input.Kind)),
		Status:           classification.Status(strings.TrimSpace(input.Status)),
		DeleteAllRelated: input.DeleteAllRelated,
	}
	var err error
	if command.ID, err = governanceDatabaseID("id", input.ID, false); err != nil {
		return classification.GovernCommand{}, err
	}
	if command.TargetID, err = governanceDatabaseID("targetId", input.TargetID, true); err != nil {
		return classification.GovernCommand{}, err
	}
	if command.ParentID, err = governanceDatabaseID("parentId", input.ParentID, true); err != nil {
		return classification.GovernCommand{}, err
	}
	for _, move := range input.ChildPlan {
		childID, childErr := governanceDatabaseID("childPlan.childId", move.ChildID, false)
		if childErr != nil {
			return classification.GovernCommand{}, childErr
		}
		parentID, parentErr := governanceDatabaseID("childPlan.parentId", move.ParentID, true)
		if parentErr != nil {
			return classification.GovernCommand{}, parentErr
		}
		command.ChildPlan = append(command.ChildPlan, classification.ChildMove{ChildID: childID, ParentID: parentID})
	}
	return command, nil
}

func governanceDatabaseID(field, raw string, optional bool) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" && optional {
		return "", nil
	}
	id, err := DatabaseID(raw)
	if err != nil {
		return "", galleryerr.Validation(field, field+" must be a UUID or compact UUID")
	}
	return id, nil
}

func governancePreview(result classification.GovernResult) *model.ClassificationGovernancePreview {
	preview := &model.ClassificationGovernancePreview{
		CatalogRevision: result.CatalogRevision,
		Outcome:         string(result.Outcome),
		Diagnostics:     make([]model.ClassificationGovernanceDiagnostic, 0, len(result.Diagnostics)),
		Plan: model.ClassificationGovernancePlan{
			ExpectedCatalogRevision: result.Plan.ExpectedCatalogRevision,
			ExpectedRequestToken:    result.Plan.ExpectedRequestToken,
			ExpectedImpactToken:     result.Plan.ExpectedImpactToken,
			Steps:                   make([]model.ClassificationGovernanceStep, 0, len(result.Plan.Steps)),
		},
	}
	for _, diagnostic := range result.Diagnostics {
		preview.Diagnostics = append(preview.Diagnostics, model.ClassificationGovernanceDiagnostic{
			Code: string(diagnostic.Code), Path: append([]string(nil), diagnostic.Path...),
			Reference: diagnostic.Reference, Params: diagnostic.Params,
		})
	}
	for _, step := range result.Plan.Steps {
		preview.Plan.Steps = append(preview.Plan.Steps, model.ClassificationGovernanceStep{
			Kind: string(step.Kind), IdentityKind: string(step.IdentityKind), SourceID: step.SourceID,
			TargetID: step.TargetID, ParentID: step.ParentID, Status: string(step.Status), AffectedCount: step.AffectedCount,
		})
	}
	return preview
}

func (s *Service) invalidateClassificationCatalog() {
	s.catalogMu.Lock()
	defer s.catalogMu.Unlock()
	s.catalog = nil
	s.catalogRevision = 0
	s.catalogCheckedAt = time.Time{}
}

func (s *Service) MarkClassificationCatalogStale() {
	s.catalogMu.Lock()
	defer s.catalogMu.Unlock()
	s.catalogCheckedAt = time.Time{}
}

func (s *Service) RefreshClassificationCatalog(ctx context.Context) error {
	s.MarkClassificationCatalogStale()
	_, err := s.classificationCatalog(ctx)
	return err
}

func classificationValidation(diagnostics []classification.Diagnostic) error {
	field := "classification"
	if len(diagnostics) == 0 {
		return galleryerr.Validation(field, "classification was rejected")
	}
	if len(diagnostics[0].Path) > 0 {
		switch diagnostics[0].Path[0] {
		case "categoryIds", "categories":
			field = "categoryIds"
		case "primaryCategoryId":
			field = "primaryCategoryId"
		case "facets":
			field = "facets"
		case "tags":
			field = "tags"
		}
	}
	return galleryerr.Validation(field, string(diagnostics[0].Code))
}

func categoryCandidates(values []classification.CandidateNode) []model.ClassificationNode {
	result := make([]model.ClassificationNode, 0, len(values))
	for _, value := range values {
		result = append(result, model.ClassificationNode{
			ID: PublicID(value.ID), ParentID: PublicID(value.ParentID), Slug: value.Slug, Name: value.Name,
			Count: value.Count, Selected: value.Selected,
		})
	}
	return result
}

func facetCandidates(values []classification.CandidateFacet) []model.ClassificationFacet {
	result := make([]model.ClassificationFacet, 0, len(values))
	for _, value := range values {
		result = append(result, model.ClassificationFacet{
			ID: PublicID(value.ID), Slug: value.Slug, Name: value.Name, Values: categoryCandidates(value.Values),
		})
	}
	return result
}
