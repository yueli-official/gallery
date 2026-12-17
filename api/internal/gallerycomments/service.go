// Package gallerycomments adapts Gallery image permissions and presentation to the comment center.
package gallerycomments

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"github.com/yueli-official/foundation/go/identifier"
	galleryservice "github.com/yueli-official/gallery/api/internal/gallery"
	"github.com/yueli-official/gallery/api/internal/galleryerr"
)

type Status string

const (
	StatusPending  Status = "pending"
	StatusApproved Status = "approved"
	StatusSpam     Status = "spam"
	StatusTrash    Status = "trash"
)

type Actor struct {
	UserKey string
	IP      string
	Agent   string
}

type CreateInput struct {
	Content        string
	ParentID       string
	AuthorName     string
	AuthorEmail    string
	AbuseAttemptID string
	ChallengeProof string
}

type Comment struct {
	Likes          int
	Liked          bool
	Own            bool
	Reported       bool
	ID             string
	ImageID        string
	ParentID       string
	UserKey        string
	AuthorName     string
	AuthorEmail    string
	AvatarMediaKey string
	Content        string
	Status         Status
	IP             string
	UserAgent      string
	CreatedAt      time.Time
	DeletedAt      *time.Time
}

type Thread struct {
	Comment Comment
	Replies []Comment
}

type ImageHead struct {
	PublicID string `orm:"public_id"`
	AssetID  string `orm:"asset_id"`
	ID       string
	Title    string
}

type AdminComment struct {
	ImagePublicID    string
	ImageAssetID     string
	ParentUserKey    string
	ParentAuthorName string
	ParentContent    string
	Comment
	ImageTitle string
}

type PublicPage struct {
	Closed    bool
	Anonymous bool
	Items     []Thread
	Total     int
	Page      int
	Size      int
}

type AdminQuery struct {
	Status    Status
	Keyword   string
	Ascending bool
	Page      int
	Size      int
}

type AdminPage struct {
	Items []AdminComment
	Total int
	Page  int
	Size  int
}

// Images is restricted to local image metadata. All thread storage and
// moderation, including validation of reply parents, belong to Center.
type Images interface {
	PublicImage(context.Context, string) (*ImageHead, error)
	CommentImages(context.Context, []string) (map[string]ImageHead, error)
}

type PublicProfile struct {
	UserKey        string
	DisplayName    string
	AvatarMediaKey string
}

type ProfileResolver interface {
	Resolve(context.Context, []string) map[string]PublicProfile
}

type Guard interface {
	Admit(context.Context, Actor, string, string) error
}

type Module struct {
	images   Images
	center   *Center
	profiles ProfileResolver
	guard    Guard
}

func New(images Images, center *Center, profiles ProfileResolver, guard Guard) *Module {
	return &Module{images: images, center: center, profiles: profiles, guard: guard}
}

func (module *Module) publicImage(ctx context.Context, rawID string) (*ImageHead, error) {
	if module.images == nil || module.center == nil {
		return nil, galleryerr.NotInitialized("comments")
	}
	id, err := galleryservice.DatabaseID(rawID)
	if err != nil {
		return nil, galleryerr.Validation("imageId", "invalid image identifier")
	}
	image, err := module.images.PublicImage(ctx, id)
	if err != nil {
		return nil, err
	}
	if image == nil || image.ID != id {
		return nil, galleryerr.NotFound("image", rawID)
	}
	return image, nil
}

func sortOrder(asc bool) string {
	if asc {
		return "asc"
	}
	return "desc"
}

func (module *Module) ListPublic(ctx context.Context, viewer, rawImageID string, ascending bool, page, size int) (*PublicPage, error) {
	image, err := module.publicImage(ctx, rawImageID)
	if err != nil {
		return nil, err
	}
	page, size = normalizePage(page, size)
	imageID := galleryservice.PublicID(image.ID)
	data, err := list(ctx, module.center, "list", viewer, pageRequest{ResourceType: "image", ResourceID: imageID, Page: page, Size: size, SortOrder: sortOrder(ascending)})
	if err != nil {
		return nil, err
	}
	items := make([]Thread, 0, len(data.Items))
	var comments []Comment
	for _, top := range data.Items {
		if !top.valid() || top.ResourceID != imageID || top.Status != StatusApproved || top.ParentID != "" {
			return nil, invalidResponse()
		}
		thread := Thread{Comment: top.comment()}
		comments = append(comments, thread.Comment)
		for _, reply := range top.Replies {
			if !reply.valid() || reply.ResourceID != imageID || reply.Status != StatusApproved || reply.ParentID != top.ID || len(reply.Replies) != 0 {
				return nil, invalidResponse()
			}
			thread.Replies = append(thread.Replies, reply.comment())
		}
		comments = append(comments, thread.Replies...)
		items = append(items, thread)
	}
	profiles := module.resolveProfiles(ctx, comments)
	for i := range items {
		items[i].Comment = module.present(items[i].Comment, profiles)
		for j, reply := range items[i].Replies {
			items[i].Replies[j] = module.present(reply, profiles)
		}
	}
	return &PublicPage{Items: items, Total: data.Total, Page: page, Size: size, Closed: data.Closed, Anonymous: data.Anonymous}, nil
}

func (module *Module) React(ctx context.Context, user, rawImageID, rawCommentID, action string, enabled bool) error {
	if user == "" {
		return galleryerr.NotAuthenticated()
	}
	if action != "like" && action != "report" {
		return galleryerr.Validation("action", "invalid comment reaction")
	}
	id, err := galleryservice.DatabaseID(rawCommentID)
	if err != nil {
		return galleryerr.Validation("commentId", "invalid comment identifier")
	}
	image, err := module.publicImage(ctx, rawImageID)
	if err != nil {
		return err
	}
	_, err = post[struct{}](ctx, module.center, action, user, map[string]any{"resourceId": galleryservice.PublicID(image.ID), "resourceType": "image", "id": galleryservice.PublicID(id), "enabled": enabled}, 204)
	return err
}

func (module *Module) Create(ctx context.Context, actor Actor, rawImageID string, input CreateInput) (Comment, bool, error) {
	content := strings.TrimSpace(input.Content)
	if n := len([]rune(content)); n < 1 || n > 5000 {
		return Comment{}, false, galleryerr.Validation("content", "comment must contain 1 to 5000 characters")
	}
	image, err := module.publicImage(ctx, rawImageID)
	if err != nil {
		return Comment{}, false, err
	}
	req := createRequest{ResourceType: "image", ResourceID: galleryservice.PublicID(image.ID), ResourceTitle: image.Title, Content: content, UserKey: strings.TrimSpace(actor.UserKey)}
	req.Pending = req.UserKey == "" || countLinks(content) > 2
	if req.UserKey == "" {
		req.AuthorName = strings.TrimSpace(input.AuthorName)
		if n := len([]rune(req.AuthorName)); n < 1 || n > 40 {
			return Comment{}, false, galleryerr.Validation("authorName", "anonymous comments require a name of at most 40 characters")
		}
		if email := strings.TrimSpace(input.AuthorEmail); email != "" && !looksLikeEmail(email) {
			return Comment{}, false, galleryerr.Validation("authorEmail", "invalid email")
		}
	}
	if strings.TrimSpace(input.ParentID) != "" {
		id, err := galleryservice.DatabaseID(input.ParentID)
		if err != nil {
			return Comment{}, false, galleryerr.Validation("parentId", "invalid parent comment identifier")
		}
		req.ParentID = galleryservice.PublicID(id)
	}
	attemptID := strings.TrimSpace(input.AbuseAttemptID)
	if attemptID == "" {
		attemptID = identifier.MustNew().String()
	}
	if module.guard != nil {
		if err := module.guard.Admit(ctx, actor, attemptID, input.ChallengeProof); err != nil {
			return Comment{}, false, err
		}
	}
	sum := sha256.Sum256([]byte(attemptID))
	req.RequestID = hex.EncodeToString(sum[:16])
	data, err := post[createResponse](ctx, module.center, "create", "", req, 201)
	if err != nil {
		return Comment{}, false, err
	}
	e := data.Comment
	if !e.valid() || e.ResourceID != req.ResourceID || e.UserKey != req.UserKey || (e.ParentID == "") != (req.ParentID == "") || data.Pending != (e.Status != StatusApproved) || (req.Pending && !data.Pending) {
		return Comment{}, false, invalidResponse()
	}
	comment := e.comment()
	return module.present(comment, module.resolveProfiles(ctx, []Comment{comment})), data.Pending, nil
}

func (module *Module) ListAdmin(ctx context.Context, actor string, query AdminQuery) (*AdminPage, error) {
	if actor == "" {
		return nil, galleryerr.Forbidden()
	}
	if module.images == nil {
		return nil, galleryerr.NotInitialized("comments")
	}
	query.Page, query.Size = normalizePage(query.Page, query.Size)
	if query.Status != "" && !validStatus(query.Status) {
		return nil, galleryerr.Validation("status", "invalid comment status")
	}
	data, err := list(ctx, module.center, "manage", actor, pageRequest{Page: query.Page, Size: query.Size, SortOrder: sortOrder(query.Ascending), Status: query.Status, Keyword: strings.TrimSpace(query.Keyword)})
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(data.Items))
	items := make([]AdminComment, 0, len(data.Items))
	for _, entry := range data.Items {
		if !entry.valid() || (query.Status != "" && query.Status != entry.Status) {
			return nil, invalidResponse()
		}
		id, _ := galleryservice.DatabaseID(entry.ResourceID)
		ids = append(ids, id)
		items = append(items, AdminComment{Comment: entry.comment(), ParentUserKey: entry.ParentUserKey, ParentAuthorName: entry.ParentAuthorName, ParentContent: entry.ParentContent, ImageTitle: entry.ResourceTitle})
	}
	images, err := module.images.CommentImages(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i, id := range ids {
		if image, ok := images[id]; ok {
			items[i].ImageTitle, items[i].ImagePublicID, items[i].ImageAssetID = image.Title, image.PublicID, image.AssetID
		}
	}
	comments := make([]Comment, 0, len(items))
	for _, item := range items {
		comments = append(comments, item.Comment)
		comments = append(comments, Comment{UserKey: item.ParentUserKey})
	}
	profiles := module.resolveProfiles(ctx, comments)
	for index := range items {
		items[index].Comment = module.present(items[index].Comment, profiles)
		if items[index].ParentContent != "" {
			parent := module.present(Comment{UserKey: items[index].ParentUserKey, AuthorName: items[index].ParentAuthorName}, profiles)
			items[index].ParentAuthorName = parent.AuthorName
			if items[index].ParentAuthorName == "" {
				items[index].ParentAuthorName = "匿名用户"
			}
		}
	}
	return &AdminPage{Items: items, Total: data.Total, Page: query.Page, Size: query.Size}, nil
}

func (module *Module) SetStatus(ctx context.Context, actor, rawID string, status Status) (Comment, error) {
	if actor == "" {
		return Comment{}, galleryerr.Forbidden()
	}
	if status != StatusApproved && status != StatusSpam && status != StatusTrash {
		return Comment{}, galleryerr.Validation("status", "invalid moderation target")
	}
	id, err := galleryservice.DatabaseID(rawID)
	if err != nil {
		return Comment{}, galleryerr.Validation("commentId", "invalid comment identifier")
	}
	id = galleryservice.PublicID(id)
	e, err := post[entry](ctx, module.center, "moderate", actor, map[string]string{"id": id, "status": string(status)}, 200)
	if err != nil {
		return Comment{}, err
	}
	if !e.valid() || e.ID != id || e.Status != status {
		return Comment{}, invalidResponse()
	}
	c := e.comment()
	return module.present(c, module.resolveProfiles(ctx, []Comment{c})), nil
}

func (module *Module) Delete(ctx context.Context, actor, rawID string) error {
	if actor == "" {
		return galleryerr.Forbidden()
	}
	id, err := galleryservice.DatabaseID(rawID)
	if err != nil {
		return galleryerr.Validation("commentId", "invalid comment identifier")
	}
	_, err = post[struct{}](ctx, module.center, "delete", actor, map[string]string{"id": galleryservice.PublicID(id)}, 204)
	return err
}

func (module *Module) present(comment Comment, profiles map[string]PublicProfile) Comment {
	if comment.UserKey != "" {
		comment.AuthorName = comment.UserKey
		if profile, ok := profiles[comment.UserKey]; ok {
			if profile.DisplayName != "" {
				comment.AuthorName = profile.DisplayName
			}
			comment.AvatarMediaKey = profile.AvatarMediaKey
		}
	}
	return comment
}

func (module *Module) resolveProfiles(ctx context.Context, comments []Comment) map[string]PublicProfile {
	if module.profiles == nil {
		return map[string]PublicProfile{}
	}
	ids := make([]string, 0, len(comments))
	seen := map[string]bool{}
	appendID := func(value string) {
		if value != "" && !seen[value] {
			seen[value] = true
			ids = append(ids, value)
		}
	}
	for _, comment := range comments {
		appendID(comment.UserKey)
	}
	return module.profiles.Resolve(ctx, ids)
}

func normalizePage(page, size int) (int, int) {
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 20
	}
	if size > 100 {
		size = 100
	}
	return page, size
}

func validStatus(status Status) bool {
	return status == StatusPending || status == StatusApproved || status == StatusSpam || status == StatusTrash
}

func looksLikeEmail(value string) bool {
	at := strings.IndexByte(value, '@')
	return at > 0 && at < len(value)-1 && strings.Contains(value[at+1:], ".")
}

func countLinks(value string) int {
	return strings.Count(strings.ToLower(value), "http://") + strings.Count(strings.ToLower(value), "https://")
}
