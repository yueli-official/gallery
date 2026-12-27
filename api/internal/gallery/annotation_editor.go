package gallery

import (
	"context"

	"github.com/yueli-official/foundation/go/identifier"
	"github.com/yueli-official/gallery/api/internal/galleryerr"
	"github.com/yueli-official/gallery/api/internal/model"
)

type annotationStore interface {
	AnnotationEditor(context.Context, []string) (*model.AnnotationEditor, error)
	EditAnnotations(context.Context, string, string, string, model.AnnotationEdit) error
}

func (s *Service) AnnotationEditor(ctx context.Context, ids []string) (*model.AnnotationEditor, error) {
	store, ok := s.store.(annotationStore)
	if !ok {
		return nil, galleryerr.NotInitialized("annotations")
	}
	if len(ids) == 0 || len(ids) > 60 {
		return nil, galleryerr.Validation("imageIds", "select up to 60 images")
	}
	keys := make([]string, 0, len(ids))
	seen := map[string]bool{}
	for _, raw := range ids {
		id, err := DatabaseID(raw)
		if err != nil || seen[id] {
			return nil, galleryerr.Validation("imageIds", "unsupported image identity")
		}
		seen[id] = true
		keys = append(keys, id)
	}
	editor, err := store.AnnotationEditor(ctx, keys)
	if err != nil {
		return nil, err
	}
	for i := range editor.Items {
		editor.Items[i].ImageID = PublicID(editor.Items[i].ImageID)
		editor.Items[i].AssetID = PublicID(editor.Items[i].AssetID)
	}
	return editor, nil
}

func (s *Service) EditAnnotations(ctx context.Context, operator string, input model.AnnotationInput) ([]model.BulkImageActionResult, error) {
	store, ok := s.store.(annotationStore)
	if !ok {
		return nil, galleryerr.NotInitialized("annotations")
	}
	if operator == "" {
		return nil, galleryerr.Forbidden()
	}
	if len(input.Items) == 0 || len(input.Items) > 60 || len(input.Version) != 64 {
		return nil, galleryerr.Validation("items", "invalid batch")
	}
	seen := map[string]bool{}
	for i, item := range input.Items {
		id, err := DatabaseID(item.ImageID)
		asset, assetErr := DatabaseID(item.AssetID)
		if err != nil || assetErr != nil || seen[id] || item.Revision < 0 ||
			item.Document == nil || item.Document.Scene == nil || item.Document.Subjects == nil || len(item.Document.Subjects) > 32 {
			return nil, galleryerr.Validation("items", "check item identities and observations")
		}
		seen[id] = true
		input.Items[i].ImageID = id
		input.Items[i].AssetID = asset
	}
	batch := identifier.MustNew().String()
	results := make([]model.BulkImageActionResult, 0, len(input.Items))
	for _, item := range input.Items {
		err := store.EditAnnotations(ctx, operator, batch, input.Version, item)
		results = append(results, model.BulkImageActionResult{ImageID: PublicID(item.ImageID), Success: err == nil, Cause: err})
	}
	return results, nil
}
