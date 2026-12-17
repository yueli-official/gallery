package gallerycomments

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/yueli-official/foundation/go/problem"
	"github.com/yueli-official/gallery/api/internal/galleryerr"
)

func expectCode(t *testing.T, err error, code string) {
	t.Helper()
	p, ok, resolveErr := problem.FromError(err, "gallery-test")
	if resolveErr != nil || !ok || p.Code != code {
		t.Fatalf("expected %s, got %v (%v)", code, err, resolveErr)
	}
}

func TestPublicThreadRejectsForeignOrUnapprovedComments(t *testing.T) {
	for name, change := range map[string]func(*entry){
		"other site":     func(e *entry) { e.Site = "tv" },
		"other resource": func(e *entry) { e.ResourceID = item(replyID).ID },
		"pending":        func(e *entry) { e.Status = StatusPending },
		"spam reply":     func(e *entry) { e.Replies[0].Status = StatusSpam },
		"orphan reply":   func(e *entry) { e.Replies[0].ParentID = item(nestedID).ID },
		"invalid id":     func(e *entry) { e.ID = "invalid" },
	} {
		t.Run(name, func(t *testing.T) {
			top, reply := item(topID), item(replyID)
			reply.ParentID = top.ID
			top.Replies = []entry{reply}
			change(&top)
			center := makeCenter(t, func(*http.Request) (*http.Response, error) {
				return response(200, pageResponse{Page: 1, Size: 20, Items: []entry{top}, Total: 1})
			})
			page, err := New(newFakeStore(), center, nil, nil).ListPublic(context.Background(), "", imageID, true, 1, 20)
			expectCode(t, err, galleryerr.CodeUpstreamFailed)
			if page != nil {
				t.Fatal("partial thread leaked")
			}
		})
	}
}

func TestReactionsAreBoundToImageAndViewer(t *testing.T) {
	store := newFakeStore()
	ctx := context.Background()
	calls := 0
	top := item(topID)
	top.Likes, top.Liked, top.Own = 1, true, true
	center := makeCenter(t, func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Header.Get("X-Comments-Actor") != "TestA123" {
			t.Fatal("missing verified viewer")
		}
		if req.URL.Path == "/v1/comments/list" {
			return response(200, pageResponse{Page: 1, Size: 20, Total: 1, Items: []entry{top}, Closed: true, Anonymous: true})
		}
		var body struct {
			ResourceID, ResourceType, ID string
			Enabled                      *bool
		}
		dec := json.NewDecoder(req.Body)
		dec.DisallowUnknownFields()
		if err := dec.Decode(&body); err != nil || body.ResourceID != top.ResourceID || body.ResourceType != "image" || body.ID != top.ID || body.Enabled == nil {
			t.Fatalf("invalid reaction: %+v (%v)", body, err)
		}
		if (req.URL.Path == "/v1/comments/like") != *body.Enabled {
			t.Fatal("wrong reaction or value")
		}
		return response(204, nil)
	})
	m := New(store, center, nil, nil)
	page, err := m.ListPublic(ctx, "TestA123", imageID, true, 1, 20)
	if err != nil || !page.Closed || !page.Anonymous || len(page.Items) != 1 || page.Items[0].Comment.Likes != 1 || !page.Items[0].Comment.Liked || !page.Items[0].Comment.Own {
		t.Fatalf("missing viewer state: %+v (%v)", page, err)
	}
	for _, action := range []string{"like", "report"} {
		if err := m.React(ctx, "TestA123", imageID, top.ID, action, action == "like"); err != nil {
			t.Fatal(err)
		}
	}
	expectCode(t, m.React(ctx, "", imageID, top.ID, "like", true), galleryerr.CodeUnauthorized)
	store.publicImage = nil
	expectCode(t, m.React(ctx, "TestA123", imageID, top.ID, "report", true), galleryerr.CodeNotFound)
	_, err = m.ListPublic(ctx, "TestA123", imageID, true, 1, 20)
	expectCode(t, err, galleryerr.CodeNotFound)
	if calls != 3 {
		t.Fatalf("unexpected calls: %d", calls)
	}
}

func TestMissingOrFailedCenterIsNotAnEmptyThread(t *testing.T) {
	ctx := context.Background()
	store := newFakeStore()
	center, err := NewCenter("", "", nil)
	if center != nil || err != nil {
		t.Fatal("absent service configuration")
	}
	if c, err := NewCenter("https://comments.invalid", "", nil); err == nil || c != nil {
		t.Fatal("partial configuration must not allow anonymous service calls")
	}
	_, err = New(store, center, nil, nil).ListPublic(ctx, "", imageID, true, 1, 20)
	expectCode(t, err, galleryerr.CodeNotInitialized)
	center = makeCenter(t, func(*http.Request) (*http.Response, error) {
		return nil, fmt.Errorf("upstream unavailable")
	})
	_, err = New(store, center, nil, nil).ListPublic(ctx, "", imageID, true, 1, 20)
	expectCode(t, err, galleryerr.CodeUpstreamFailed)
}
