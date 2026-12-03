package gallery

import (
	"context"
	"math"
	"sort"
	"strings"

	"github.com/yueli-official/foundation/go/classification"
	"github.com/yueli-official/gallery/api/internal/galleryerr"
	"github.com/yueli-official/gallery/api/internal/model"
)

func (s *Service) Discovery(ctx context.Context, seed string) (*model.Discovery, error) {
	if s.store == nil {
		return nil, galleryerr.NotInitialized("store")
	}
	settings, err := s.store.SiteSettings(ctx)
	if err != nil {
		return nil, err
	}
	if settings == nil {
		return nil, galleryerr.NotInitialized("site_settings")
	}
	normalizeAppearance(&settings.Appearance)
	if err := s.prepareAppearance(ctx, &settings.Appearance); err != nil {
		return nil, err
	}
	seed = strings.TrimSpace(seed)
	if seed == "" {
		seed = s.clock().UTC().Format("2006-01-02")
	}
	candidates, err := s.store.RandomCandidates(ctx, bounded(settings.RandomCandidateSize, 40, 2000, 240))
	if err != nil {
		return nil, err
	}
	images := seededDiverse(seed, candidates, bounded(settings.RandomBatchSize, 12, 80, 30))
	catalog, err := s.classificationCatalog(ctx)
	if err != nil {
		return nil, err
	}
	preparation := catalog.Discover(classification.DiscoverRequest{PolicyKey: "gallery.image.public", CandidateProjection: classification.CandidateProjectionAvailable})
	factRequest := preparation.FactRequest()
	countGroups, freshnessToken, err := s.store.ClassificationCandidateCounts(ctx, model.ImageQuery{}, factRequest.CountGroups)
	if err != nil {
		return nil, err
	}
	discovery := preparation.Complete(classification.DiscoverFacts{
		CatalogRevision: factRequest.CatalogRevision,
		RequestToken:    factRequest.RequestToken,
		FreshnessToken:  freshnessToken,
		CountGroups:     countGroups,
	})
	if discovery.Outcome != classification.OutcomeAccepted {
		return nil, classificationValidation(discovery.Diagnostics)
	}
	tags, err := s.store.PublicTagCandidates(ctx, model.ImageQuery{}, discovery.FilterPlan, 24)
	if err != nil {
		return nil, err
	}
	categories := categoryCandidates(discovery.Candidates.Categories)
	spotlight := make([]model.SpotlightCharacter, 0)
	if presentation, ok := s.store.(DiscoveryPresentationStore); ok {
		spotlight, err = presentation.SpotlightCharacters(ctx)
		if err != nil {
			return nil, err
		}
		covers, err := presentation.CategoryCovers(ctx)
		if err != nil {
			return nil, err
		}
		for index := range categories {
			if cover, ok := covers[categories[index].Slug]; ok {
				categories[index].CoverURL = cover.ImageURL
				categories[index].CoverThumb = cover.ThumbURL
				categories[index].CoverAccent = cover.Accent
			}
		}
	}
	normalizeCards(images)
	if err := s.prepareCards(ctx, images); err != nil {
		return nil, err
	}
	normalizeTagCandidates(tags, "")
	return &model.Discovery{
		Site:       *settings,
		Seed:       seed,
		Images:     images,
		Categories: categories,
		Facets:     facetCandidates(discovery.Candidates.Facets),
		Tags:       nonNilTagCandidates(tags),
		Spotlight:  spotlight,
	}, nil
}

func (s *Service) SiteSettings(ctx context.Context) (*model.SiteSettings, error) {
	if s.store == nil {
		return nil, galleryerr.NotInitialized("store")
	}
	settings, err := s.store.SiteSettings(ctx)
	if err != nil {
		return nil, err
	}
	if settings == nil {
		return nil, galleryerr.NotInitialized("site_settings")
	}
	normalizeAppearance(&settings.Appearance)
	if err := s.prepareAppearance(ctx, &settings.Appearance); err != nil {
		return nil, err
	}
	return settings, nil
}

func (s *Service) HomePresentation(ctx context.Context) (*model.HomePresentation, error) {
	store, ok := s.store.(HomePresentationStore)
	if !ok {
		return &model.HomePresentation{
			Spotlight:  []model.SpotlightCharacter{},
			Categories: []model.CategoryCover{},
		}, nil
	}
	return store.HomePresentation(ctx)
}

func (s *Service) UpdateHomePresentation(ctx context.Context, input model.HomePresentationUpdateInput) (*model.HomePresentation, error) {
	store, ok := s.store.(HomePresentationStore)
	if !ok {
		return nil, galleryerr.NotInitialized("home_presentation")
	}
	if len(input.Spotlight) > 8 {
		return nil, galleryerr.Validation("spotlight", "at most 8 spotlight characters")
	}
	if len(input.Categories) > 12 {
		return nil, galleryerr.Validation("categories", "at most 12 category covers")
	}
	seen := make(map[string]struct{}, len(input.Spotlight))
	for index := range input.Spotlight {
		value := &input.Spotlight[index]
		value.ID = strings.TrimSpace(value.ID)
		value.Name = strings.TrimSpace(value.Name)
		value.Series = strings.TrimSpace(value.Series)
		value.Faction = strings.TrimSpace(value.Faction)
		value.ImageURL = strings.TrimSpace(value.ImageURL)
		value.ThumbURL = strings.TrimSpace(value.ThumbURL)
		value.Accent = strings.TrimSpace(value.Accent)
		value.Wash = strings.TrimSpace(value.Wash)
		if value.ID == "" || value.Name == "" || value.ImageURL == "" {
			return nil, galleryerr.Validation("spotlight", "id, name and imageUrl are required")
		}
		if _, exists := seen[value.ID]; exists {
			return nil, galleryerr.Validation("spotlight", "duplicate spotlight id")
		}
		seen[value.ID] = struct{}{}
		value.Position = index + 1
	}
	for index := range input.Categories {
		value := &input.Categories[index]
		value.CategorySlug = strings.TrimSpace(value.CategorySlug)
		value.ImageURL = strings.TrimSpace(value.ImageURL)
		value.ThumbURL = strings.TrimSpace(value.ThumbURL)
		value.Accent = strings.TrimSpace(value.Accent)
		if value.CategorySlug == "" || value.ImageURL == "" {
			return nil, galleryerr.Validation("categories", "categorySlug and imageUrl are required")
		}
	}
	if err := store.ReplaceHomePresentation(ctx, input); err != nil {
		return nil, err
	}
	return store.HomePresentation(ctx)
}

func (s *Service) UpdateSiteSettings(ctx context.Context, input model.SiteSettingsUpdateInput) (*model.SiteSettings, error) {
	if s.store == nil {
		return nil, galleryerr.NotInitialized("store")
	}
	if policy := input.SubmissionPolicy; policy != nil {
		switch policy.Mode {
		case "guest", "user", "admin":
		default:
			return nil, galleryerr.Validation("submissionPolicy.mode", "invalid submission mode")
		}
		if policy.GuestDailyLimit < 1 || policy.GuestDailyLimit > 1000 ||
			policy.UserDailyLimit < 1 || policy.UserDailyLimit > 1000 ||
			policy.AdminDailyLimit < 1 || policy.AdminDailyLimit > 9999 {
			return nil, galleryerr.Validation("submissionPolicy", "daily limits are outside the supported range")
		}
	}
	if input.Appearance != nil {
		if err := s.validateAppearance(ctx, input.Appearance); err != nil {
			return nil, err
		}
	}
	input.Name = strings.TrimSpace(input.Name)
	input.Title = strings.TrimSpace(input.Title)
	input.Description = strings.TrimSpace(input.Description)
	input.SearchPlaceholder = strings.TrimSpace(input.SearchPlaceholder)
	input.FooterTagline = strings.TrimSpace(input.FooterTagline)
	if input.Name == "" || len([]rune(input.Name)) > 80 {
		return nil, galleryerr.Validation("name", "name is required and must be at most 80 characters")
	}
	if input.Title == "" || len([]rune(input.Title)) > 120 {
		return nil, galleryerr.Validation("title", "title is required and must be at most 120 characters")
	}
	if len([]rune(input.Description)) > 320 {
		return nil, galleryerr.Validation("description", "description must be at most 320 characters")
	}
	if input.SearchPlaceholder == "" || len([]rune(input.SearchPlaceholder)) > 120 {
		return nil, galleryerr.Validation("searchPlaceholder", "search placeholder is required and must be at most 120 characters")
	}
	if len([]rune(input.FooterTagline)) > 240 {
		return nil, galleryerr.Validation("footerTagline", "footer tagline must be at most 240 characters")
	}
	if input.RandomCandidateSize < 40 || input.RandomCandidateSize > 2000 {
		return nil, galleryerr.Validation("randomCandidateSize", "random candidate size must be between 40 and 2000")
	}

	expected := map[string]struct{}{
		"random":      {},
		"collections": {},
		"latest":      {},
		"trending":    {},
	}
	seenPositions := make(map[int]struct{}, len(expected))
	for index := range input.HomeSections {
		section := &input.HomeSections[index]
		section.Key = strings.TrimSpace(section.Key)
		section.Title = strings.TrimSpace(section.Title)
		section.ActionLabel = strings.TrimSpace(section.ActionLabel)
		if _, ok := expected[section.Key]; !ok {
			return nil, galleryerr.Validation("homeSections", "unsupported or duplicate home section")
		}
		delete(expected, section.Key)
		if section.Position < 0 || section.Position > 3 {
			return nil, galleryerr.Validation("homeSections", "home section position must be between 0 and 3")
		}
		if _, exists := seenPositions[section.Position]; exists {
			return nil, galleryerr.Validation("homeSections", "home section positions must be unique")
		}
		seenPositions[section.Position] = struct{}{}
		if section.Title == "" || len([]rune(section.Title)) > 80 {
			return nil, galleryerr.Validation("homeSections", "section title is required and must be at most 80 characters")
		}
		if len([]rune(section.ActionLabel)) > 40 {
			return nil, galleryerr.Validation("homeSections", "section action label is too long")
		}
		minimum, maximum := 1, 24
		if section.Key == "random" {
			minimum, maximum = 12, 60
		}
		if section.Key == "collections" {
			maximum = 12
		}
		if section.ItemLimit < minimum || section.ItemLimit > maximum {
			return nil, galleryerr.Validation("homeSections", "section item limit is outside the supported range")
		}
	}
	if len(input.HomeSections) != 4 || len(expected) != 0 {
		return nil, galleryerr.Validation("homeSections", "all four home sections are required")
	}
	value, err := s.store.UpdateSiteSettings(ctx, input)
	if err == nil && value != nil {
		normalizeAppearance(&value.Appearance)
		if err := s.prepareAppearance(ctx, &value.Appearance); err != nil {
			return nil, err
		}
	}
	return value, err
}

func (s *Service) SubmissionOptions(ctx context.Context) (*model.SubmissionOptions, error) {
	catalog, err := s.classificationCatalog(ctx)
	if err != nil {
		return nil, err
	}
	preparation := catalog.Discover(classification.DiscoverRequest{
		PolicyKey:           "gallery.image.public",
		CandidateProjection: classification.CandidateProjectionActive,
	})
	factRequest := preparation.FactRequest()
	result := preparation.Complete(classification.DiscoverFacts{
		CatalogRevision: factRequest.CatalogRevision,
		RequestToken:    factRequest.RequestToken,
	})
	if result.Outcome != classification.OutcomeAccepted {
		return nil, classificationValidation(result.Diagnostics)
	}
	facets := facetCandidates(result.Candidates.Facets)
	snapshot, err := s.store.ClassificationSnapshot(ctx)
	if err != nil {
		return nil, err
	}
	for _, policy := range snapshot.Policies {
		if policy.Key != "gallery.image.public" {
			continue
		}
		for _, rule := range policy.Facets {
			for i := range facets {
				if facets[i].ID == PublicID(string(rule.FacetID)) {
					facets[i].MinValues = rule.MinValues
					facets[i].MaxValues = rule.MaxValues
				}
			}
		}
	}
	return &model.SubmissionOptions{
		Categories: categoryCandidates(result.Candidates.Categories),
		Facets:     facets,
	}, nil
}

func (s *Service) Images(ctx context.Context, query model.ImageQuery) (*model.ImagePage, error) {
	if !oneOf(query.Orientation, "", "landscape", "portrait", "square") {
		return nil, galleryerr.Validation("orientation", "unsupported orientation")
	}
	if query.MinLongEdge < 0 || query.MinLongEdge > 32768 {
		return nil, galleryerr.Validation("minLongEdge", "unsupported image dimension")
	}
	query.Search = strings.TrimSpace(query.Search)
	query.Tag = strings.TrimSpace(query.Tag)
	query.Page = bounded(query.Page, 1, 100000, 1)
	query.PageSize = bounded(query.PageSize, 12, 60, 24)
	query.Sort = defaultString(strings.TrimSpace(query.Sort), "newest")
	if !oneOf(query.Sort, "newest", "oldest", "title_asc", "title_desc") {
		return nil, galleryerr.Validation("sort", "unsupported sort")
	}
	discoverRequest, err := publicDiscoverRequest(query)
	if err != nil {
		return nil, err
	}
	catalog, err := s.classificationCatalog(ctx)
	if err != nil {
		return nil, err
	}
	discoverRequest.CandidateProjection = classification.CandidateProjectionAvailable
	featuresID := ""
	if len(discoverRequest.Facets) > 0 {
		facets, projectionErr := activeFacetCandidates(catalog)
		if projectionErr != nil {
			return nil, projectionErr
		}
		for _, facet := range facets {
			if facet.Slug == imageFeaturesSlug {
				featuresID = facet.ID
			}
		}
	}
	query.ConjunctiveFacetOwner = featuresID
	for _, filter := range discoverRequest.Facets {
		if query.MatchAll || filter.Facet.Value == imageFeaturesSlug || (featuresID != "" && filter.Facet.Value == featuresID) {
			for _, reference := range filter.Values {
				p := catalog.Discover(classification.DiscoverRequest{PolicyKey: "gallery.image.public", Facets: []classification.FacetFilter{{Facet: filter.Facet, Values: []classification.Reference{reference}}}})
				facts := p.FactRequest()
				resolved := p.Complete(classification.DiscoverFacts{CatalogRevision: facts.CatalogRevision, RequestToken: facts.RequestToken})
				if resolved.Outcome != classification.OutcomeAccepted {
					return nil, classificationValidation(resolved.Diagnostics)
				}
				for _, group := range resolved.FilterPlan.Groups {
					if group.Kind == classification.FilterGroupFacet {
						query.RequiredFacetGroups = append(query.RequiredFacetGroups, model.ImageFacetMatchGroup{OwnerID: group.OwnerID, ValueIDs: group.ValueIDs})
					}
				}
			}
		}
	}
	preparation := catalog.Discover(discoverRequest)
	factRequest := preparation.FactRequest()
	countGroups, freshnessToken, err := s.store.ClassificationCandidateCounts(ctx, query, factRequest.CountGroups)
	if err != nil {
		return nil, err
	}
	discovery := preparation.Complete(classification.DiscoverFacts{
		CatalogRevision: factRequest.CatalogRevision,
		RequestToken:    factRequest.RequestToken,
		FreshnessToken:  freshnessToken,
		CountGroups:     countGroups,
	})
	diagnostics := classificationDiagnostics(discovery.Diagnostics)
	if discovery.Outcome == classification.OutcomeRejected {
		return nil, classificationValidation(discovery.Diagnostics)
	}
	if discovery.Outcome == classification.OutcomeNonExecutable {
		return &model.ImagePage{
			Items: []model.ImageCard{}, Page: query.Page, PageSize: query.PageSize,
			Diagnostics: diagnostics,
			Categories:  categoryCandidates(discovery.Candidates.Categories), Facets: facetCandidates(discovery.Candidates.Facets),
			Tags: []model.TagCandidate{},
		}, nil
	}
	tags, err := s.store.PublicTagCandidates(ctx, query, discovery.FilterPlan, 24)
	if err != nil {
		return nil, err
	}
	items, total, err := s.store.ListImages(ctx, query, discovery.FilterPlan)
	if err != nil {
		return nil, err
	}
	normalizeCards(items)
	if err := s.prepareCards(ctx, items); err != nil {
		return nil, err
	}
	normalizeTagCandidates(tags, query.Tag)
	pages := 0
	if total > 0 {
		pages = int(math.Ceil(float64(total) / float64(query.PageSize)))
	}
	return &model.ImagePage{
		Items: nonNilCards(items), Page: query.Page, PageSize: query.PageSize,
		Total: total, TotalPages: pages, Diagnostics: diagnostics,
		Categories: categoryCandidates(discovery.Candidates.Categories), Facets: facetCandidates(discovery.Candidates.Facets),
		Tags: nonNilTagCandidates(tags),
	}, nil
}

func publicDiscoverRequest(query model.ImageQuery) (classification.DiscoverRequest, error) {
	request := classification.DiscoverRequest{PolicyKey: "gallery.image.public"}
	for _, raw := range query.CategoryRefs {
		request.Categories = append(request.Categories, classificationReference(raw))
	}
	byFacet := make(map[string][]classification.Reference)
	for _, raw := range query.FacetRefs {
		facet, value, found := strings.Cut(strings.TrimSpace(raw), ":")
		if !found || strings.TrimSpace(facet) == "" || strings.TrimSpace(value) == "" {
			return classification.DiscoverRequest{}, galleryerr.Validation("facets", "facet filters must use facet:value")
		}
		facet = strings.TrimSpace(facet)
		byFacet[facet] = append(byFacet[facet], classificationReference(value))
	}
	facetKeys := make([]string, 0, len(byFacet))
	for facet := range byFacet {
		facetKeys = append(facetKeys, facet)
	}
	sort.Strings(facetKeys)
	for _, facet := range facetKeys {
		request.Facets = append(request.Facets, classification.FacetFilter{
			Facet: classificationReference(facet), Values: byFacet[facet],
		})
	}
	return request, nil
}

func classificationReference(raw string) classification.Reference {
	value := strings.TrimSpace(raw)
	if id, err := DatabaseID(value); err == nil {
		return classification.Reference{Kind: classification.ReferenceByID, Value: id}
	}
	return classification.Reference{Kind: classification.ReferenceBySlug, Value: value}
}

func classificationDiagnostics(values []classification.Diagnostic) []model.ClassificationDiagnostic {
	result := make([]model.ClassificationDiagnostic, 0, len(values))
	for _, value := range values {
		result = append(result, model.ClassificationDiagnostic{
			Code: string(value.Code), Path: append([]string(nil), value.Path...),
			Reference: value.Reference, Params: value.Params,
		})
	}
	return result
}

func (s *Service) Image(ctx context.Context, rawID, userID string) (*model.ImageDetail, error) {
	value, err := s.loadImage(ctx, rawID, userID)
	if err != nil {
		return nil, err
	}
	normalizeDetail(value)
	if err := s.prepareMedia(ctx, []mediaTarget{{value.AssetID, &value.Delivery}}); err != nil {
		return nil, err
	}
	return value, nil
}

func (s *Service) loadImage(ctx context.Context, rawID, userID string) (*model.ImageDetail, error) {
	id, err := DatabaseID(rawID)
	if err != nil {
		return nil, galleryerr.NotFound("image", strings.TrimSpace(rawID))
	}
	value, err := s.store.Image(ctx, id, strings.TrimSpace(userID))
	if err != nil {
		return nil, err
	}
	if value == nil {
		gone, tombstoneErr := s.store.HasTombstone(ctx, id)
		if tombstoneErr != nil {
			return nil, tombstoneErr
		}
		if gone {
			return nil, galleryerr.Gone("image", PublicID(id))
		}
		return nil, galleryerr.NotFound("image", PublicID(id))
	}
	return value, nil
}

func (s *Service) RelatedImages(ctx context.Context, rawID string, limit int) ([]model.RelatedImage, error) {
	id, err := DatabaseID(rawID)
	if err != nil {
		return nil, galleryerr.NotFound("image", strings.TrimSpace(rawID))
	}
	_, err = s.loadImage(ctx, rawID, "")
	if err != nil {
		return nil, err
	}
	values, err := s.store.RelatedImages(ctx, id, bounded(limit, 1, 24, 8))
	if err != nil {
		return nil, err
	}
	if values == nil {
		values = []model.RelatedImage{}
	}
	for index := range values {
		values[index].ID = PublicID(values[index].ID)
		values[index].Metrics = model.Metrics{
			Views: values[index].ViewCount, Favorites: values[index].FavoriteCount,
		}
		if values[index].Reasons == nil {
			values[index].Reasons = []model.RelatedImageReason{}
		}
	}
	targets := make([]mediaTarget, 0, len(values))
	for i := range values {
		targets = append(targets, mediaTarget{values[i].AssetID, &values[i].Delivery})
	}
	if err := s.prepareMedia(ctx, targets); err != nil {
		return nil, err
	}
	return values, nil
}

func (s *Service) Ranking(ctx context.Context, kind, window string) (*model.Ranking, error) {
	kind = defaultString(strings.TrimSpace(kind), "trending")
	window = defaultString(strings.TrimSpace(window), "7d")
	if !oneOf(kind, "trending", "most_viewed", "most_favorited") || !oneOf(window, "24h", "7d", "30d", "all") {
		return nil, galleryerr.Validation("ranking", "unsupported ranking kind or window")
	}
	value, err := s.store.Ranking(ctx, kind, window, 60)
	if err != nil {
		return nil, err
	}
	if value == nil {
		value = &model.Ranking{Kind: kind, Window: window, Images: []model.ImageCard{}}
	}
	value.Kind, value.Window = kind, window
	value.Images = nonNilCards(value.Images)
	normalizeCards(value.Images)
	if err := s.prepareCards(ctx, value.Images); err != nil {
		return nil, err
	}
	return value, nil
}
