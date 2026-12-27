package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/yueli-official/gallery/api/internal/model"
)

type GetAnnotationEditorReq struct {
	g.Meta   `path:"/api/v1/gallery/admin/annotations" method:"GET" tags:"Gallery admin" summary:"Read versioned image and subject observations"`
	ImageIDs string `p:"imageIds" v:"required"`
}
type GetAnnotationEditorRes struct{ model.AnnotationEditor }

type EditAnnotationsReq struct {
	g.Meta `path:"/api/v1/gallery/admin/annotations" method:"PUT" tags:"Gallery admin" summary:"Revise observations with per-image optimistic concurrency"`
	model.AnnotationInput
}
type EditAnnotationsRes struct {
	Results []model.BulkImageActionResult `json:"results"`
}
