package controller

import (
	"context"
	"net/url"
	"strings"
	"time"

	"github.com/gogf/gf/v2/net/ghttp"
	foundationauth "github.com/yueli-official/foundation/go/auth"
	"github.com/yueli-official/foundation/go/authorization"
	"github.com/yueli-official/foundation/go/identifier"
	v1 "github.com/yueli-official/gallery/api/api/v1"
	"github.com/yueli-official/gallery/api/internal/galleryauthz"
	"github.com/yueli-official/gallery/api/internal/gallerycomments"
	"github.com/yueli-official/gallery/api/internal/galleryerr"
)

// The OIDC subject can be pairwise. The verified user_key and the PAT
// verification result are the two sources of the public Identity key.
func commentUser(ctx context.Context, required bool) (string, error) {
	p, ok := foundationauth.FromContext(ctx)
	if !ok || p == nil || p.SubjectKind == foundationauth.SubjectGuest {
		if required {
			return "", galleryerr.NotAuthenticated()
		}
		return "", nil
	}
	if !p.IsUser() {
		return "", galleryerr.Forbidden()
	}
	value, _ := p.Claim("user_key")
	key, _ := value.(string)
	if p.IsPersonalToken() {
		key = p.Subject
	}
	if _, err := identifier.CompactURLV1.Parse(key); err != nil {
		return "", galleryerr.Forbidden()
	}
	return key, nil
}

func commentManager(ctx context.Context, capability authorization.CapabilityKey) (string, error) {
	if _, err := requireCapability(ctx, capability); err != nil {
		return "", err
	}
	return commentUser(ctx, true)
}

type PublicComments struct{ module *gallerycomments.Module }

func NewPublicComments(module *gallerycomments.Module) *PublicComments {
	return &PublicComments{module: module}
}

func (controller *PublicComments) ListImageComments(ctx context.Context, req *v1.ListImageCommentsReq) (*v1.ListImageCommentsRes, error) {
	order := strings.ToLower(strings.TrimSpace(req.SortOrder))
	if order == "" {
		order = "asc"
	}
	if order != "asc" && order != "desc" {
		return nil, galleryerr.Validation("sortOrder", "unsupported public comment sort order")
	}
	viewer, err := commentUser(ctx, false)
	if err != nil {
		return nil, err
	}
	if r := ghttp.RequestFromCtx(ctx); r != nil {
		r.Response.Header().Set("Cache-Control", "private, no-store")
	}
	page, err := controller.module.ListPublic(ctx, viewer, req.ImageID, order == "asc", req.Page, req.Size)
	if err != nil {
		return nil, err
	}
	return &v1.ListImageCommentsRes{Closed: page.Closed, Anonymous: page.Anonymous, Items: publicCommentViews(page.Items), Total: page.Total, Page: page.Page, Size: page.Size}, nil
}

func (controller *PublicComments) CreateImageComment(ctx context.Context, req *v1.CreateImageCommentReq) (*v1.CreateImageCommentRes, error) {
	user, err := commentUser(ctx, false)
	if err != nil {
		return nil, err
	}
	actor := gallerycomments.Actor{UserKey: user}
	request := ghttp.RequestFromCtx(ctx)
	if request != nil {
		actor.IP = request.GetClientIp()
		actor.Agent = request.Request.UserAgent()
	}
	comment, pending, err := controller.module.Create(ctx, actor, req.ImageID, gallerycomments.CreateInput{
		Content: req.Content, ParentID: req.ParentID, AuthorName: req.AuthorName,
		AuthorEmail: req.AuthorEmail, AbuseAttemptID: req.AbuseAttemptID, ChallengeProof: req.ChallengeProof,
	})
	if err != nil {
		return nil, err
	}
	writeSuccess(ctx, 201, "")
	return &v1.CreateImageCommentRes{Comment: publicCommentView(comment), Pending: pending}, nil
}

type Comments struct{ module *gallerycomments.Module }

func NewComments(module *gallerycomments.Module) *Comments { return &Comments{module: module} }

// Reactions require the authenticated route group. The public request cannot
// choose a user, site, or private center action.
func (controller *Comments) setReaction(ctx context.Context, imageID, commentID, action string, enabled *bool) (*v1.SetImageCommentReactionRes, error) {
	user, err := commentUser(ctx, true)
	if err != nil {
		return nil, err
	}
	if enabled == nil {
		return nil, galleryerr.Validation("enabled", "required")
	}
	if err := controller.module.React(ctx, user, imageID, commentID, action, *enabled); err != nil {
		return nil, err
	}
	writeSuccess(ctx, 204, "")
	return &v1.SetImageCommentReactionRes{}, nil
}

func (controller *Comments) SetImageCommentLike(ctx context.Context, req *v1.SetImageCommentLikeReq) (*v1.SetImageCommentReactionRes, error) {
	return controller.setReaction(ctx, req.ImageID, req.CommentID, "like", req.Enabled)
}

func (controller *Comments) SetImageCommentReport(ctx context.Context, req *v1.SetImageCommentReportReq) (*v1.SetImageCommentReactionRes, error) {
	return controller.setReaction(ctx, req.ImageID, req.CommentID, "report", req.Enabled)
}

func (controller *Comments) ListAdminComments(ctx context.Context, req *v1.ListAdminCommentsReq) (*v1.ListAdminCommentsRes, error) {
	actor, err := commentManager(ctx, galleryauthz.CapabilityCommentRead)
	if err != nil {
		return nil, err
	}
	if req.SortBy != "" && req.SortBy != "createdAt" {
		return nil, galleryerr.Validation("sortBy", "unsupported comment sort field")
	}
	if req.SortOrder != "" && req.SortOrder != "asc" && req.SortOrder != "desc" {
		return nil, galleryerr.Validation("sortOrder", "unsupported comment sort order")
	}
	page, err := controller.module.ListAdmin(ctx, actor, gallerycomments.AdminQuery{
		Status: gallerycomments.Status(strings.TrimSpace(req.Status)), Keyword: req.Q,
		Ascending: req.SortOrder == "asc", Page: req.Page, Size: req.Size,
	})
	if err != nil {
		return nil, err
	}
	return &v1.ListAdminCommentsRes{Items: adminCommentViews(page.Items), Total: page.Total, Page: page.Page, Size: page.Size}, nil
}

func (controller *Comments) ModerateComment(ctx context.Context, req *v1.ModerateCommentReq) (*v1.ModerateCommentRes, error) {
	actor, err := commentManager(ctx, galleryauthz.CapabilityCommentModerate)
	if err != nil {
		return nil, err
	}
	comment, err := controller.module.SetStatus(ctx, actor, req.CommentID, gallerycomments.Status(req.Status))
	if err != nil {
		return nil, err
	}
	return &v1.ModerateCommentRes{Comment: adminCommentView(gallerycomments.AdminComment{Comment: comment})}, nil
}

func (controller *Comments) DeleteComment(ctx context.Context, req *v1.DeleteCommentReq) (*v1.DeleteCommentRes, error) {
	actor, err := commentManager(ctx, galleryauthz.CapabilityCommentDelete)
	if err != nil {
		return nil, err
	}
	if err := controller.module.Delete(ctx, actor, req.CommentID); err != nil {
		return nil, err
	}
	writeSuccess(ctx, 204, "")
	return &v1.DeleteCommentRes{}, nil
}

func publicCommentViews(threads []gallerycomments.Thread) []v1.CommentView {
	result := make([]v1.CommentView, 0, len(threads))
	for _, thread := range threads {
		view := publicCommentView(thread.Comment)
		for _, reply := range thread.Replies {
			view.Replies = append(view.Replies, publicCommentView(reply))
		}
		result = append(result, view)
	}
	return result
}

func publicCommentView(comment gallerycomments.Comment) v1.CommentView {
	return v1.CommentView{
		ID: comment.ID, ParentID: comment.ParentID, AuthorName: comment.AuthorName,
		AvatarURL: commentAvatarURL(comment.AvatarMediaKey), IsAnonymous: comment.UserKey == "", Likes: comment.Likes, Liked: comment.Liked,
		Own: comment.Own, Reported: comment.Reported,
		Content: comment.Content, CreatedAt: comment.CreatedAt.UTC().Format(time.RFC3339),
	}
}

func adminCommentViews(comments []gallerycomments.AdminComment) []v1.AdminCommentView {
	result := make([]v1.AdminCommentView, 0, len(comments))
	for _, comment := range comments {
		result = append(result, adminCommentView(comment))
	}
	return result
}

func adminCommentView(item gallerycomments.AdminComment) v1.AdminCommentView {
	comment := item.Comment
	return v1.AdminCommentView{
		ImageAssetID:     item.ImageAssetID,
		ParentAuthorName: item.ParentAuthorName, ParentContent: item.ParentContent,
		ID: comment.ID, ImageID: comment.ImageID, ImagePublicID: item.ImagePublicID, ImageTitle: item.ImageTitle,
		ParentID: comment.ParentID, AuthorName: comment.AuthorName,
		AvatarURL: commentAvatarURL(comment.AvatarMediaKey), AuthorEmail: comment.AuthorEmail,
		UserKey: comment.UserKey, Content: comment.Content, Status: string(comment.Status),
		IP: comment.IP, CreatedAt: comment.CreatedAt.UTC().Format(time.RFC3339),
	}
}

func commentAvatarURL(mediaKey string) string {
	if strings.TrimSpace(mediaKey) == "" {
		return ""
	}
	return "/media/" + url.PathEscape(mediaKey) + "?format=webp&preset=thumbnail&v=1"
}
