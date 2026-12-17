package gallerycomments

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	galleryservice "github.com/yueli-official/gallery/api/internal/gallery"
)

const (
	testServiceToken = "unit-test-service-token-for-comments"
	imageID          = "019b1000-0000-7000-9000-000000000001"
	topID            = "019b5000-0000-7000-9000-000000000001"
	replyID          = "019b5000-0000-7000-9000-000000000002"
	nestedID         = "019b5000-0000-7000-9000-000000000003"
)

type fakeStore struct {
	publicImage *ImageHead
	inserted    []createRequest
	status      Status
	deleted     string
	ascending   bool
	calls       int
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		publicImage: &ImageHead{ID: imageID, Title: "海岸晨光"},
	}
}

func (store *fakeStore) PublicImage(context.Context, string) (*ImageHead, error) {
	return store.publicImage, nil
}
func (store *fakeStore) CommentImages(_ context.Context, ids []string) (map[string]ImageHead, error) {
	return map[string]ImageHead{imageID: {ID: imageID, PublicID: "M8x5aBB1", AssetID: "image-asset", Title: "当前图名"}}, nil
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func response(status int, data any) (*http.Response, error) {
	b, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	content := "application/json"
	if status >= 400 {
		content = "application/problem+json"
	}
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {content}}, Body: io.NopCloser(bytes.NewReader(b))}, nil
}
func item(id string) entry {
	return entry{Site: "gallery", ResourceType: "image", ResourceID: galleryservice.PublicID(imageID), ID: galleryservice.PublicID(id), UserKey: "TestA123", Content: "示例", Status: StatusApproved, CreatedAt: time.Now().UTC()}
}

func makeCenter(t *testing.T, send transport) *Center {
	t.Helper()
	c, err := NewCenter("http://comment-center.invalid", testServiceToken, &http.Client{Transport: send})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func fakeCenter(t *testing.T, store *fakeStore) *Center {
	t.Helper()
	return makeCenter(t, func(req *http.Request) (*http.Response, error) {
		store.calls++
		if req.Method != "POST" || req.Header.Get("Authorization") != "Bearer "+testServiceToken || req.Header.Get("Cookie") != "" {
			t.Fatal("unexpected service credentials")
		}
		action := strings.TrimPrefix(req.URL.Path, "/v1/comments/")
		actor := ""
		if action == "manage" || action == "moderate" || action == "delete" {
			actor = "Admin123"
		}
		if got := req.Header.Get("X-Comments-Actor"); got != actor {
			t.Fatalf("incorrect trusted actor: %q", got)
		}
		body := json.NewDecoder(req.Body)
		body.DisallowUnknownFields()
		top, reply := item(topID), item(replyID)
		reply.ParentID = top.ID
		switch action {
		case "list", "manage":
			var q pageRequest
			if err := body.Decode(&q); err != nil {
				t.Fatal(err)
			}
			store.ascending = q.SortOrder == "asc"
			if action == "list" {
				if q.ResourceType != "image" || q.ResourceID != top.ResourceID {
					t.Fatal("resource missing or incorrect")
				}
				top.Replies = []entry{reply}
				return response(200, pageResponse{Items: []entry{top}, Total: 1, Page: q.Page, Size: q.Size})
			}
			reply.ParentContent = "原文"
			reply.ParentUserKey = "parent-user"
			reply.ResourceTitle = "之前的图名"
			return response(200, pageResponse{Items: []entry{reply}, Total: 1, Page: q.Page, Size: q.Size})
		case "create":
			var draft createRequest
			if err := body.Decode(&draft); err != nil {
				t.Fatal(err)
			}
			if draft.ResourceID != top.ResourceID || draft.ResourceType != "image" || draft.ResourceTitle != store.publicImage.Title || len(draft.RequestID) != 32 {
				t.Fatal("incomplete draft")
			}
			store.inserted = append(store.inserted, draft)
			c := item(nestedID)
			if draft.ParentID != "" {
				c.ParentID = top.ID
			}
			c.AuthorName, c.UserKey, c.Content = draft.AuthorName, draft.UserKey, draft.Content
			if draft.Pending {
				c.Status = StatusPending
			}
			return response(201, createResponse{Comment: c, Pending: draft.Pending})
		case "moderate", "delete":
			var data struct {
				ID     string
				Status Status
			}
			if err := body.Decode(&data); err != nil {
				t.Fatal(err)
			}
			if data.ID != top.ID {
				t.Fatal("wrong comment id")
			}
			if action == "delete" {
				store.deleted = topID
				return response(204, nil)
			}
			store.status = data.Status
			top.Status = data.Status
			return response(200, top)
		}
		t.Fatalf("unexpected action %s", action)
		return nil, nil
	})
}

func TestCreateCommentProjectsMemberAndAnonymousStates(t *testing.T) {
	store := newFakeStore()
	module := New(store, fakeCenter(t, store), nil, nil)

	member, pending, err := module.Create(context.Background(), Actor{UserKey: "TestA123"}, imageID, CreateInput{Content: "  很喜欢这张图  "})
	if err != nil {
		t.Fatal(err)
	}
	if pending || member.Status != StatusApproved || member.UserKey != "TestA123" || member.Content != "很喜欢这张图" {
		t.Fatalf("member comment = %#v, pending=%v", member, pending)
	}

	anonymous, pending, err := module.Create(context.Background(), Actor{}, imageID, CreateInput{Content: "匿名留言", AuthorName: "  访客  "})
	if err != nil {
		t.Fatal(err)
	}
	if !pending || anonymous.Status != StatusPending || anonymous.AuthorName != "访客" {
		t.Fatalf("anonymous comment = %#v, pending=%v", anonymous, pending)
	}
}

func TestReplyToReplyFlattensToTopLevelThread(t *testing.T) {
	store := newFakeStore()
	module := New(store, fakeCenter(t, store), nil, nil)

	created, _, err := module.Create(context.Background(), Actor{UserKey: "TestA123"}, imageID, CreateInput{
		Content: "继续回复", ParentID: replyID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(store.inserted) != 1 || store.inserted[0].ParentID != galleryservice.PublicID(replyID) {
		t.Fatal("requested reply not passed to center")
	}
	wantParent := galleryservice.PublicID(topID)
	if created.ParentID != wantParent {
		t.Fatalf("parent = %q, want top-level %q", created.ParentID, wantParent)
	}
}

func TestListPublicBuildsTwoLevelThreads(t *testing.T) {
	store := newFakeStore()
	module := New(store, fakeCenter(t, store), nil, nil)
	page, err := module.ListPublic(context.Background(), "", imageID, true, 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || len(page.Items) != 1 || len(page.Items[0].Replies) != 1 {
		t.Fatalf("page = %#v", page)
	}
	if !store.ascending {
		t.Fatal("public sort order was not passed to the persistence adapter")
	}
	if _, err := module.ListPublic(context.Background(), "", imageID, false, 1, 20); err != nil {
		t.Fatal(err)
	}
	if store.ascending {
		t.Fatal("descending public sort order was not passed to the persistence adapter")
	}
}

func TestCommentValidationAndModeration(t *testing.T) {
	store := newFakeStore()
	module := New(store, fakeCenter(t, store), nil, nil)

	if _, _, err := module.Create(context.Background(), Actor{}, imageID, CreateInput{Content: "匿名但没名字"}); err == nil {
		t.Fatal("anonymous comment without a name must fail")
	}
	store.publicImage = nil
	if _, _, err := module.Create(context.Background(), Actor{UserKey: "TestA123"}, imageID, CreateInput{Content: "隐藏图片"}); err == nil {
		t.Fatal("non-public image must fail")
	}
	store.publicImage = &ImageHead{ID: imageID, Title: "海岸晨光"}
	if _, err := module.SetStatus(context.Background(), "Admin123", topID, StatusPending); err == nil {
		t.Fatal("moderation cannot move a comment back to pending")
	}
	if _, err := module.SetStatus(context.Background(), "Admin123", topID, StatusSpam); err != nil {
		t.Fatal(err)
	}
	if store.status != StatusSpam {
		t.Fatalf("status = %q", store.status)
	}
	if err := module.Delete(context.Background(), "Admin123", topID); err != nil {
		t.Fatal(err)
	}
	if store.deleted != topID {
		t.Fatalf("deleted = %q", store.deleted)
	}
}

type contextProfiles struct{ t *testing.T }

func (p contextProfiles) Resolve(_ context.Context, ids []string) map[string]PublicProfile {
	found := false
	for _, id := range ids {
		if id == "parent-user" {
			found = true
		}
	}
	if !found {
		p.t.Fatal("parent outside page must be included in profile lookup")
	}
	return map[string]PublicProfile{"parent-user": {DisplayName: "原作者昵称"}}
}
func TestAdminReplyResolvesParentProfileOutsidePage(t *testing.T) {
	store := newFakeStore()
	page, err := New(store, fakeCenter(t, store), contextProfiles{t}, nil).ListAdmin(context.Background(), "Admin123", AdminQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Items[0].ImageTitle != "当前图名" || page.Items[0].ImagePublicID != "M8x5aBB1" || page.Items[0].ImageAssetID != "image-asset" {
		t.Fatal("missing current image metadata")
	}
	if page.Items[0].ParentAuthorName != "原作者昵称" {
		t.Fatalf("parent profile missing: %+v", page.Items[0])
	}
}
