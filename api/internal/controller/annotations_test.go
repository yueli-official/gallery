package controller

import (
	"testing"

	"github.com/yueli-official/foundation/go/authorization"
	v1 "github.com/yueli-official/gallery/api/api/v1"
)

func TestAnnotationControllersRequireGalleryPermissions(t *testing.T) {
	service, _ := newGalleryAuthorization(t)
	user := authorization.SubjectRef{Kind: authorization.SubjectUser, ID: "visitor"}
	ctx := authorizationContext(t, user, []string{"admin"}, service)
	// An identity role alone cannot reach the Gallery service or persist data.
	controller := &Admin{}
	if _, err := controller.GetAnnotationEditor(ctx, &v1.GetAnnotationEditorReq{ImageIDs: "ignored"}); err == nil {
		t.Fatal("unprivileged reader accepted")
	}
	if _, err := controller.EditAnnotations(ctx, &v1.EditAnnotationsReq{}); err == nil {
		t.Fatal("unprivileged editor accepted")
	}
}
