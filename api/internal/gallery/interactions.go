package gallery

import (
	"context"
	"math"
	"net/url"
	"strings"

	"github.com/yueli-official/gallery/api/internal/galleryerr"
	"github.com/yueli-official/gallery/api/internal/model"
)

func (s *Service) Favorites(ctx context.Context, userID string, page, size int, order string) (*model.CollectionDetail, error) {
	if s.collections == nil {
		return nil, galleryerr.NotInitialized("collection")
	}
	value, err := s.collections.EnsureFavorites(ctx, strings.TrimSpace(userID))
	if err != nil {
		return nil, err
	}
	page, size, order = bounded(page, 1, 100000, 1), bounded(size, 12, 60, 24), strings.TrimSpace(order)
	if order == "" {
		order = "newest"
	}
	if !oneOf(order, "newest", "oldest", "title_asc", "title_desc") {
		return nil, galleryerr.Validation("sort", "unsupported favorites sort")
	}
	detail, err := s.store.FavoritesDetail(ctx, value.ID, page, size, order)
	if err != nil {
		return nil, err
	}
	if detail == nil {
		detail = &model.CollectionDetail{Collection: *value, Images: []model.ImageCard{}}
	}
	detail.Page, detail.PageSize = page, size
	detail.Total = detail.ItemCount
	if detail.Images == nil {
		detail.Images = []model.ImageCard{}
	}
	if detail.ItemCount > 0 {
		detail.TotalPages = int(math.Ceil(float64(detail.ItemCount) / float64(size)))
	}
	detail.ID = PublicID(detail.ID)
	normalizeCards(detail.Images)
	if err := s.prepareCards(ctx, detail.Images); err != nil {
		return nil, err
	}
	detail.Total = detail.ItemCount
	if detail.Images == nil {
		detail.Images = []model.ImageCard{}
	}
	return detail, nil
}

func (s *Service) SetFavorite(ctx context.Context, userID, rawImageID string, favorite bool, expectedVersion int64) (*model.Collection, error) {
	if s.collections == nil {
		return nil, galleryerr.NotInitialized("collection")
	}
	imageID, err := DatabaseID(rawImageID)
	if err != nil {
		return nil, galleryerr.NotFound("image", rawImageID)
	}
	favorites, err := s.collections.EnsureFavorites(ctx, strings.TrimSpace(userID))
	if err != nil {
		return nil, err
	}
	if expectedVersion == 0 {
		expectedVersion = favorites.Version
	}
	var add, remove []string
	if favorite {
		add = []string{imageID}
	} else {
		remove = []string{imageID}
	}
	value, err := s.collections.Mutate(ctx, userID, favorites.ID, expectedVersion, add, remove)
	if err == nil {
		eventType := "favorite"
		if !favorite {
			eventType = "unfavorite"
		}
		_ = s.store.RecordEvent(ctx, model.Subject{Kind: "user", ID: userID}, imageID, model.EventInput{Type: eventType})
	}
	if value != nil {
		value.ID = PublicID(value.ID)
	}
	return value, err
}

func (s *Service) Report(ctx context.Context, subject model.Subject, rawImageID string, input model.CaseInput) (*model.Case, error) {
	if subject.ID != "" {
		if err := normalizeSubject(&subject); err != nil {
			return nil, err
		}
	}
	imageID, err := DatabaseID(rawImageID)
	if err != nil {
		return nil, galleryerr.NotFound("image", rawImageID)
	}
	input.Kind = defaultString(strings.TrimSpace(input.Kind), "report")
	if !oneOf(input.Kind, "report", "source_correction", "metadata_correction") {
		return nil, galleryerr.Validation("kind", "unsupported public case kind")
	}
	input.Reason = strings.TrimSpace(input.Reason)
	input.Description = strings.TrimSpace(input.Description)
	input.ProposedSourceURL = strings.TrimSpace(input.ProposedSourceURL)
	if input.Kind == "report" && input.Reason == "" {
		return nil, galleryerr.Validation("reason", "reason is required")
	}
	if input.Kind == "source_correction" {
		parsed, parseErr := url.ParseRequestURI(input.ProposedSourceURL)
		if parseErr != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			return nil, galleryerr.Validation("proposedSourceUrl", "an absolute HTTP or HTTPS URL is required")
		}
	}
	if input.Kind == "metadata_correction" {
		if !oneOf(subject.Kind, "user", "guest") || strings.TrimSpace(subject.ID) == "" {
			return nil, galleryerr.Forbidden()
		}
		if len([]rune(input.Description)) > 2000 {
			return nil, galleryerr.Validation("description", "correction note is too long")
		}
		if err := s.validateMetadataCorrection(ctx, input.ProposedMetadata); err != nil {
			return nil, err
		}
		input.Reason = "图片信息补充"
		input.ProposedSourceURL = ""
	} else if input.ProposedMetadata != nil {
		return nil, galleryerr.Validation("proposedMetadata", "metadata belongs to a metadata correction")
	}
	value, err := s.store.CreateCase(ctx, subject, imageID, input)
	if err == nil && input.Kind == "report" {
		_ = s.store.RecordEvent(ctx, subject, imageID, model.EventInput{Type: "report"})
	}
	if err == nil {
		if normalizeErr := normalizeCase(value); normalizeErr != nil {
			return nil, normalizeErr
		}
	}
	return value, err
}

func (s *Service) TrackEvent(ctx context.Context, subject model.Subject, rawImageID string, input model.EventInput) error {
	imageID, err := DatabaseID(rawImageID)
	if err != nil {
		return galleryerr.NotFound("image", rawImageID)
	}
	input.Type = strings.TrimSpace(input.Type)
	input.SessionKey = strings.TrimSpace(input.SessionKey)
	if !oneOf(input.Type, "grid_exposure", "qualified_view", "share") {
		return galleryerr.Validation("type", "unsupported public event type")
	}
	if len(input.SessionKey) > 160 {
		return galleryerr.Validation("sessionKey", "session key is too long")
	}
	return s.store.RecordEvent(ctx, subject, imageID, input)
}
