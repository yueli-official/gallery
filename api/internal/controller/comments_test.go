package controller

import (
	"context"
	"testing"

	foundationauth "github.com/yueli-official/foundation/go/auth"
	"github.com/yueli-official/gallery/api/internal/testidentity"
)

func TestCommentActorComesFromVerifiedIdentity(t *testing.T) {
	base := context.Background()
	member := foundationauth.NewContext(base, testidentity.UserWithKey(t, "pairwise-subject", "TestA123"))
	pat := galleryPersonalContext(t, "TestA123", "gallery.comment.create")
	for _, ctx := range []context.Context{member, pat} {
		if key, err := commentUser(ctx, true); err != nil || key != "TestA123" {
			t.Fatalf("comment actor = %q, err = %v", key, err)
		}
	}
	for _, ctx := range []context.Context{
		foundationauth.NewContext(base, testidentity.User(t, "pairwise-subject", nil, nil)),
		foundationauth.NewContext(base, testidentity.UserWithKey(t, "pairwise-subject", "bad-key")),
		foundationauth.NewContext(base, testidentity.Client(t, "other-service", nil)),
	} {
		if key, err := commentUser(ctx, false); err == nil || key != "" {
			t.Fatal("non-public subject must not become an author or be downgraded to guest")
		}
	}
	guest := foundationauth.NewContext(base, testidentity.Guest(t, "guest-token", nil))
	for _, ctx := range []context.Context{base, guest} {
		if key, err := commentUser(ctx, false); err != nil || key != "" {
			t.Fatal("guest must not publish an identifier")
		}
		if _, err := commentUser(ctx, true); err == nil {
			t.Fatal("guest must not react")
		}
	}
	if _, err := NewComments(nil).setReaction(member, "image", "comment", "like", nil); err == nil {
		t.Fatal("missing enabled must not revoke an existing reaction")
	}
	for _, action := range []string{"like", "report"} {
		if allowsPersonalRoute(pat, "PUT", "/api/v1/gallery/images/image/comments/comment/"+action) {
			t.Fatal("posting capability must not grant reaction access")
		}
	}
}
