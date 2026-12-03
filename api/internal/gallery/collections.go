package gallery

import (
	"context"
	"math"
	"strings"

	"github.com/yueli-official/gallery/api/internal/collection"
	"github.com/yueli-official/gallery/api/internal/galleryerr"
	"github.com/yueli-official/gallery/api/internal/model"
)

func (s *Service) Collections(ctx context.Context) ([]model.Collection, error) {
	values, err := s.store.PublicCollections(ctx)
	if values == nil {
		values = []model.Collection{}
	}
	for index := range values {
		normalizeCollection(&values[index])
	}
	if err != nil {
		return nil, err
	}
	if err := s.prepareCollections(ctx, values); err != nil {
		return nil, err
	}
	return values, err
}

func (s *Service) AdminCollections(ctx context.Context) ([]model.Collection, error) {
	values, err := s.store.EditorialCollections(ctx)
	if values == nil {
		values = []model.Collection{}
	}
	for index := range values {
		normalizeCollection(&values[index])
	}
	if err != nil {
		return nil, err
	}
	if err := s.prepareCollections(ctx, values); err != nil {
		return nil, err
	}
	return values, err
}

func (s *Service) Collection(ctx context.Context, slug string, page, size int) (*model.CollectionDetail, error) {
	value, err := s.store.PublicCollection(ctx, strings.TrimSpace(slug), bounded(page, 1, 100000, 1), bounded(size, 12, 60, 24))
	if err != nil {
		return nil, err
	}
	if value == nil {
		return nil, galleryerr.NotFound("collection", strings.TrimSpace(slug))
	}
	normalizeCollection(&value.Collection)
	if err := s.prepareMedia(ctx, []mediaTarget{{value.CoverAssetID, &value.CoverDelivery}}); err != nil {
		return nil, err
	}
	normalizeCards(value.Images)
	if err := s.prepareCards(ctx, value.Images); err != nil {
		return nil, err
	}
	value.Total = value.ItemCount
	if value.Images == nil {
		value.Images = []model.ImageCard{}
	}
	value.Page = bounded(page, 1, 100000, 1)
	value.PageSize = bounded(size, 12, 60, 24)
	if value.ItemCount > 0 {
		value.TotalPages = int(math.Ceil(float64(value.ItemCount) / float64(value.PageSize)))
	}
	return value, nil
}

func (s *Service) AdminCollection(ctx context.Context, rawID string, page, size int) (*model.CollectionDetail, error) {
	id, err := DatabaseID(rawID)
	if err != nil {
		return nil, galleryerr.NotFound("collection", strings.TrimSpace(rawID))
	}
	page = bounded(page, 1, 100000, 1)
	size = bounded(size, 12, 60, 24)
	value, err := s.store.CollectionDetail(ctx, id, page, size)
	if err != nil {
		return nil, err
	}
	if value == nil || value.Kind != collection.KindEditorial || value.OwnerID != "gallery" {
		return nil, galleryerr.NotFound("collection", rawID)
	}
	normalizeCollection(&value.Collection)
	if err := s.prepareMedia(ctx, []mediaTarget{{value.CoverAssetID, &value.CoverDelivery}}); err != nil {
		return nil, err
	}
	normalizeCards(value.Images)
	if err := s.prepareCards(ctx, value.Images); err != nil {
		return nil, err
	}
	value.Total = value.ItemCount
	if value.Images == nil {
		value.Images = []model.ImageCard{}
	}
	value.Page, value.PageSize = page, size
	if value.ItemCount > 0 {
		value.TotalPages = int(math.Ceil(float64(value.ItemCount) / float64(size)))
	}
	return value, nil
}

func (s *Service) CreateEditorialCollection(ctx context.Context, operator string, input model.EditorialCollectionInput) (*model.Collection, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.Description = strings.TrimSpace(input.Description)
	input.Slug = strings.ToLower(strings.TrimSpace(input.Slug))
	input.Visibility = defaultString(strings.TrimSpace(input.Visibility), "private")
	if input.Name == "" {
		return nil, galleryerr.Validation("name", "name is required")
	}
	if input.Slug == "" || strings.ContainsAny(input.Slug, " /?#") {
		return nil, galleryerr.Validation("slug", "slug must be a URL-safe segment")
	}
	if !oneOf(input.Visibility, "private", "public") {
		return nil, galleryerr.Validation("visibility", "visibility must be private or public")
	}
	value, err := s.store.CreateEditorialCollection(ctx, strings.TrimSpace(operator), input)
	if value != nil {
		value.ID = PublicID(value.ID)
	}
	return value, err
}

func (s *Service) UpdateEditorialCollection(ctx context.Context, rawID string, input model.EditorialCollectionUpdateInput) (*model.Collection, error) {
	id, err := DatabaseID(rawID)
	if err != nil {
		return nil, galleryerr.NotFound("collection", rawID)
	}
	input.Name = strings.TrimSpace(input.Name)
	input.Description = strings.TrimSpace(input.Description)
	input.Slug = strings.ToLower(strings.TrimSpace(input.Slug))
	input.Visibility = strings.TrimSpace(input.Visibility)
	input.SEOTitle = strings.TrimSpace(input.SEOTitle)
	input.SEODescription = strings.TrimSpace(input.SEODescription)
	if input.Name == "" || input.Slug == "" || strings.ContainsAny(input.Slug, " /?#") {
		return nil, galleryerr.Validation("collection", "name and a URL-safe slug are required")
	}
	if !oneOf(input.Visibility, "private", "public") {
		return nil, galleryerr.Validation("visibility", "visibility must be private or public")
	}
	if input.CoverImageID != "" {
		input.CoverImageID, err = DatabaseID(input.CoverImageID)
		if err != nil {
			return nil, galleryerr.Validation("coverImageId", "cover image ID must be a UUID or compact UUID")
		}
	}
	value, err := s.store.UpdateEditorialCollection(ctx, id, input)
	if value != nil {
		normalizeCollection(value)
		if err := s.prepareMedia(ctx, []mediaTarget{{value.CoverAssetID, &value.CoverDelivery}}); err != nil {
			return nil, err
		}
	}
	return value, err
}

func (s *Service) ReorderEditorialMembers(ctx context.Context, rawID string, input model.EditorialCollectionOrderInput) (*model.Collection, error) {
	id, err := DatabaseID(rawID)
	if err != nil {
		return nil, galleryerr.NotFound("collection", rawID)
	}
	seen := make(map[string]struct{}, len(input.ImageIDs))
	for index, rawImageID := range input.ImageIDs {
		imageID, parseErr := DatabaseID(rawImageID)
		if parseErr != nil {
			return nil, galleryerr.Validation("imageIds", "image IDs must be UUIDs or compact UUIDs")
		}
		if _, exists := seen[imageID]; exists {
			return nil, galleryerr.Validation("imageIds", "image IDs must be unique")
		}
		seen[imageID] = struct{}{}
		input.ImageIDs[index] = imageID
	}
	value, err := s.store.ReorderEditorialMembers(ctx, id, input.Version, input.ImageIDs)
	if value != nil {
		normalizeCollection(value)
		if err := s.prepareMedia(ctx, []mediaTarget{{value.CoverAssetID, &value.CoverDelivery}}); err != nil {
			return nil, err
		}
	}
	return value, err
}

func (s *Service) MutateEditorialMembers(ctx context.Context, rawCollectionID string, input model.MemberMutationInput) (*model.Collection, error) {
	if s.collections == nil {
		return nil, galleryerr.NotInitialized("collection")
	}
	collectionID, err := DatabaseID(rawCollectionID)
	if err != nil {
		return nil, galleryerr.NotFound("collection", rawCollectionID)
	}
	for index, rawID := range input.Add {
		id, parseErr := DatabaseID(rawID)
		if parseErr != nil {
			return nil, galleryerr.Validation("add", "image IDs must be UUIDs or compact UUIDs")
		}
		input.Add[index] = id
	}
	for index, rawID := range input.Remove {
		id, parseErr := DatabaseID(rawID)
		if parseErr != nil {
			return nil, galleryerr.Validation("remove", "image IDs must be UUIDs or compact UUIDs")
		}
		input.Remove[index] = id
	}
	value, err := s.collections.Mutate(ctx, "gallery", collectionID, input.Version, input.Add, input.Remove)
	if value != nil {
		value.ID = PublicID(value.ID)
	}
	return value, err
}
