package dao

import (
	"context"

	"github.com/yueli-official/gallery/api/internal/gallerycomments"
)

var _ gallerycomments.Images = (*PG)(nil)

func (store *PG) PublicImage(ctx context.Context, imageID string) (*gallerycomments.ImageHead, error) {
	var image *gallerycomments.ImageHead
	err := store.db.Model("gallery_images").Ctx(ctx).
		Fields("id, title").
		Where("id", imageID).
		Where("processing_state", "ready").
		WhereIn("review_state", []string{"not_required", "approved"}).
		Where("publication_state", "published").
		Where("safety_state", "safe").
		Where("public_rendition_ready", true).
		Where("deleted_at IS NULL").
		Limit(1).
		Scan(&image)
	return image, err
}

// CommentImages returns only the image metadata needed on the moderation page.
// The public comment route must use PublicImage, never this administrative query.
func (store *PG) CommentImages(ctx context.Context, imageIDs []string) (map[string]gallerycomments.ImageHead, error) {
	result := make(map[string]gallerycomments.ImageHead, len(imageIDs))
	if len(imageIDs) == 0 {
		return result, nil
	}
	var rows []gallerycomments.ImageHead
	if err := store.db.Model("gallery_images").Ctx(ctx).
		Fields("id, public_id, title, CASE WHEN public_rendition_ready AND deleted_at IS NULL THEN asset_id::text ELSE '' END AS asset_id").
		WhereIn("id", imageIDs).Scan(&rows); err != nil {
		return nil, err
	}
	for _, image := range rows {
		result[image.ID] = image
	}
	return result, nil
}
