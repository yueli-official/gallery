package controller

import (
	"context"

	v1 "github.com/yueli-official/gallery/api/api/v1"
	"github.com/yueli-official/gallery/api/internal/galleryauthz"
)

func (c *Admin) GetAnnotationEditor(ctx context.Context, req *v1.GetAnnotationEditorReq) (*v1.GetAnnotationEditorRes, error) {
	if _, err := requireCapability(ctx, galleryauthz.CapabilityImageRead); err != nil {
		return nil, err
	}
	editor, err := c.service.AnnotationEditor(ctx, splitCSV(req.ImageIDs))
	if err != nil {
		return nil, err
	}
	return &v1.GetAnnotationEditorRes{AnnotationEditor: *editor}, nil
}

func (c *Admin) EditAnnotations(ctx context.Context, req *v1.EditAnnotationsReq) (*v1.EditAnnotationsRes, error) {
	operator, err := requireCapability(ctx, galleryauthz.CapabilityImageUpdate)
	if err != nil {
		return nil, err
	}
	items, err := c.service.EditAnnotations(ctx, operator, req.AnnotationInput)
	if err != nil {
		return nil, err
	}
	return &v1.EditAnnotationsRes{Results: imageBatch(ctx, items)}, nil
}
