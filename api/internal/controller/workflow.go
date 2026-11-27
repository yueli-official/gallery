package controller

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/yueli-official/foundation/go/abuse"
	foundationauth "github.com/yueli-official/foundation/go/auth"
	"github.com/yueli-official/foundation/go/identifier"
	v1 "github.com/yueli-official/gallery/api/api/v1"
	galleryservice "github.com/yueli-official/gallery/api/internal/gallery"
	"github.com/yueli-official/gallery/api/internal/galleryauthz"
	"github.com/yueli-official/gallery/api/internal/galleryerr"
	"github.com/yueli-official/gallery/api/internal/model"
)

type Workflow struct{ service *galleryservice.Service }

func NewWorkflow(service *galleryservice.Service) *Workflow { return &Workflow{service: service} }

func (c *Workflow) CreateSubmission(ctx context.Context, req *v1.CreateSubmissionReq) (*v1.CreateSubmissionRes, error) {
	subject, err := requiredSubject(ctx)
	if err != nil {
		return nil, err
	}
	var administrator bool
	if subject.Kind == "user" {
		administrator, err = authorizationService(ctx).SubmissionAdministrator(ctx)
		if err != nil {
			return nil, galleryerr.AuthorizationUnavailable()
		}
	}
	policy, err := c.service.SubmissionPolicy(ctx)
	if err != nil {
		return nil, err
	}
	dailyLimit := policy.DailyLimit(subject.Kind, administrator)
	if dailyLimit == 0 {
		return nil, galleryerr.Forbidden()
	}
	attemptID := strings.TrimSpace(req.AbuseAttemptID)
	if attemptID == "" {
		attemptID = identifier.MustNew().String()
	}
	request := ghttp.RequestFromCtx(ctx)
	if request == nil {
		return nil, galleryerr.AbuseUnavailable()
	}
	admission, err := c.service.AdmitSubmission(
		ctx, subject, request.GetClientIp(), attemptID, req.ChallengeProof,
	)
	if err != nil {
		if abuse.IsKind(err, abuse.ErrorConflict) {
			return nil, galleryerr.AbuseAttemptReplayed()
		}
		return nil, galleryerr.AbuseUnavailable()
	}
	switch admission.Disposition {
	case abuse.DispositionAllow:
		if admission.Replay {
			return nil, galleryerr.AbuseAttemptReplayed()
		}
	case abuse.DispositionChallenge:
		return nil, galleryerr.ChallengeRequired(attemptID)
	default:
		return nil, galleryerr.RateLimited()
	}
	allowed, err := c.service.ConsumeSubmissionQuota(ctx, subject, dailyLimit)
	if err != nil {
		return nil, galleryerr.AbuseUnavailable()
	}
	if !allowed {
		return nil, galleryerr.RateLimited()
	}
	value, err := c.service.Submit(ctx, subject, req.SubmissionInput)
	if err != nil {
		return nil, err
	}
	writeSuccess(ctx, 201, "")
	return &v1.CreateSubmissionRes{Submission: *value}, nil
}

func (c *Workflow) ClaimGuestSubmissions(ctx context.Context, _ *v1.ClaimGuestSubmissionsReq) (*v1.ClaimGuestSubmissionsRes, error) {
	principal, ok := foundationauth.FromContext(ctx)
	if !ok || principal == nil || !principal.HasScope("guest:claim") {
		return nil, galleryerr.Forbidden()
	}
	guestClaim, _ := principal.Claim("guest_subject")
	guestSubject := valueString(guestClaim)
	subjectKind, _ := principal.Claim("subject_kind")
	if guestSubject == "" || valueString(subjectKind) != "user" {
		return nil, galleryerr.Forbidden()
	}
	claimed, err := c.service.ClaimGuestSubmissions(ctx, guestSubject, principal.Subject)
	if err != nil {
		return nil, err
	}
	return &v1.ClaimGuestSubmissionsRes{Claimed: claimed}, nil
}

func (c *Workflow) ListMySubmissions(ctx context.Context, req *v1.ListMySubmissionsReq) (*v1.ListMySubmissionsRes, error) {
	subject, err := requiredSubject(ctx)
	if err != nil {
		return nil, err
	}
	query := galleryservice.MySubmissionQuery(req.Page, req.Size, req.Outcome, req.ProcessingState, req.ReviewState)
	values, total, err := c.service.MySubmissions(ctx, subject, query)
	pages := 0
	if total > 0 {
		pages = (total + query.PageSize - 1) / query.PageSize
	}
	return &v1.ListMySubmissionsRes{
		Submissions: itemsOrEmpty(values), Total: total, Page: query.Page, PageSize: query.PageSize, TotalPages: pages,
	}, err
}

func (c *Workflow) WithdrawSubmission(ctx context.Context, req *v1.WithdrawSubmissionReq) (*v1.WithdrawSubmissionRes, error) {
	subject, err := requiredSubject(ctx)
	if err != nil {
		return nil, err
	}
	value, err := c.service.Withdraw(ctx, subject, req.SubmissionID)
	if err != nil {
		return nil, err
	}
	return &v1.WithdrawSubmissionRes{Submission: *value}, nil
}

func (c *Workflow) GetFavorites(ctx context.Context, req *v1.GetFavoritesReq) (*v1.GetFavoritesRes, error) {
	subject, err := requiredUser(ctx)
	if err != nil {
		return nil, err
	}
	value, err := c.service.Favorites(ctx, subject.ID, req.Page, req.Size, req.Sort)
	if err != nil {
		return nil, err
	}
	return &v1.GetFavoritesRes{Collection: *value}, nil
}

func (c *Workflow) AddFavorite(ctx context.Context, req *v1.AddFavoriteReq) (*v1.AddFavoriteRes, error) {
	subject, err := requiredUser(ctx)
	if err != nil {
		return nil, err
	}
	value, err := c.service.SetFavorite(ctx, subject.ID, req.ImageID, true, req.Version)
	if err != nil {
		return nil, err
	}
	return &v1.AddFavoriteRes{Collection: *value}, nil
}

func (c *Workflow) RemoveFavorite(ctx context.Context, req *v1.RemoveFavoriteReq) (*v1.RemoveFavoriteRes, error) {
	subject, err := requiredUser(ctx)
	if err != nil {
		return nil, err
	}
	value, err := c.service.SetFavorite(ctx, subject.ID, req.ImageID, false, req.Version)
	if err != nil {
		return nil, err
	}
	return &v1.RemoveFavoriteRes{Collection: *value}, nil
}

type Admin struct{ service *galleryservice.Service }

func NewAdmin(service *galleryservice.Service) *Admin { return &Admin{service: service} }

func (c *Admin) GetAdminOverview(ctx context.Context, req *v1.GetAdminOverviewReq) (*v1.GetAdminOverviewRes, error) {
	if _, err := requireCapability(ctx, galleryauthz.CapabilityDashboardRead); err != nil {
		return nil, err
	}
	value, err := c.service.AdminOverview(ctx, req.Days)
	if err != nil {
		return nil, err
	}
	return &v1.GetAdminOverviewRes{Overview: *value}, nil
}

func (c *Admin) GetAdminSiteSettings(ctx context.Context, _ *v1.GetAdminSiteSettingsReq) (*v1.GetAdminSiteSettingsRes, error) {
	if _, err := requireCapability(ctx, galleryauthz.CapabilityDiscoveryRead); err != nil {
		return nil, err
	}
	value, err := c.service.SiteSettings(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.GetAdminSiteSettingsRes{Site: *value}, nil
}

func (c *Admin) UpdateAdminSiteSettings(ctx context.Context, req *v1.UpdateAdminSiteSettingsReq) (*v1.UpdateAdminSiteSettingsRes, error) {
	if _, err := requireCapability(ctx, galleryauthz.CapabilityDiscoveryManage); err != nil {
		return nil, err
	}
	value, err := c.service.UpdateSiteSettings(ctx, req.SiteSettingsUpdateInput)
	if err != nil {
		return nil, err
	}
	return &v1.UpdateAdminSiteSettingsRes{Site: *value}, nil
}

func (c *Admin) GetAdminHomePresentation(ctx context.Context, _ *v1.GetAdminHomePresentationReq) (*v1.GetAdminHomePresentationRes, error) {
	if _, err := requireCapability(ctx, galleryauthz.CapabilityDiscoveryRead); err != nil {
		return nil, err
	}
	value, err := c.service.HomePresentation(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.GetAdminHomePresentationRes{Presentation: *value}, nil
}

func (c *Admin) UpdateAdminHomePresentation(ctx context.Context, req *v1.UpdateAdminHomePresentationReq) (*v1.UpdateAdminHomePresentationRes, error) {
	if _, err := requireCapability(ctx, galleryauthz.CapabilityDiscoveryManage); err != nil {
		return nil, err
	}
	value, err := c.service.UpdateHomePresentation(ctx, req.HomePresentationUpdateInput)
	if err != nil {
		return nil, err
	}
	return &v1.UpdateAdminHomePresentationRes{Presentation: *value}, nil
}

func (c *Admin) GetClassificationCatalog(ctx context.Context, _ *v1.GetClassificationCatalogReq) (*v1.GetClassificationCatalogRes, error) {
	if _, err := requireCapability(ctx, galleryauthz.CapabilityClassificationRead); err != nil {
		return nil, err
	}
	catalog, err := c.service.ClassificationCatalog(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.GetClassificationCatalogRes{Catalog: *catalog}, nil
}

func (c *Admin) ListClassificationTags(ctx context.Context, req *v1.ListClassificationTagsReq) (*v1.ListClassificationTagsRes, error) {
	if _, err := requireCapability(ctx, galleryauthz.CapabilityClassificationRead); err != nil {
		return nil, err
	}
	page, err := c.service.ClassificationTags(ctx, req.Cursor, req.Size)
	if err != nil {
		return nil, err
	}
	return &v1.ListClassificationTagsRes{ClassificationTagPage: *page}, nil
}

func (c *Admin) CreateClassificationIdentity(ctx context.Context, req *v1.CreateClassificationIdentityReq) (*v1.CreateClassificationIdentityRes, error) {
	operator, err := requireCapability(ctx, galleryauthz.CapabilityClassificationGovern)
	if err != nil {
		return nil, err
	}
	identity, err := c.service.CreateClassificationIdentity(ctx, operator, req.ClassificationIdentityCreateInput)
	if err != nil {
		return nil, err
	}
	writeSuccess(ctx, 201, "")
	return &v1.CreateClassificationIdentityRes{Identity: *identity}, nil
}

func (c *Admin) UpdateClassificationIdentity(ctx context.Context, req *v1.UpdateClassificationIdentityReq) (*v1.UpdateClassificationIdentityRes, error) {
	operator, err := requireCapability(ctx, galleryauthz.CapabilityClassificationGovern)
	if err != nil {
		return nil, err
	}
	identity, err := c.service.UpdateClassificationIdentity(ctx, operator, req.IdentityID, req.ClassificationIdentityUpdateInput)
	if err != nil {
		return nil, err
	}
	return &v1.UpdateClassificationIdentityRes{Identity: *identity}, nil
}

func (c *Admin) ListClassificationTagProposals(ctx context.Context, req *v1.ListClassificationTagProposalsReq) (*v1.ListClassificationTagProposalsRes, error) {
	if _, err := requireCapability(ctx, galleryauthz.CapabilityClassificationRead); err != nil {
		return nil, err
	}
	proposals, total, err := c.service.ClassificationTagProposals(ctx, req.Status, req.Page, req.Size)
	return &v1.ListClassificationTagProposalsRes{Proposals: itemsOrEmpty(proposals), Total: total, Page: boundedPage(req.Page), Size: boundedSize(req.Size, 30)}, err
}

func (c *Admin) ReviewClassificationTagProposal(ctx context.Context, req *v1.ReviewClassificationTagProposalReq) (*v1.ReviewClassificationTagProposalRes, error) {
	operator, err := requireCapability(ctx, galleryauthz.CapabilityClassificationProposalReview)
	if err != nil {
		return nil, err
	}
	proposal, err := c.service.ReviewClassificationTagProposal(ctx, operator, req.ProposalID, req.ClassificationTagProposalReviewInput)
	if err != nil {
		return nil, err
	}
	return &v1.ReviewClassificationTagProposalRes{Proposal: *proposal}, nil
}

func (c *Admin) PreviewClassificationGovernance(ctx context.Context, req *v1.PreviewClassificationGovernanceReq) (*v1.PreviewClassificationGovernanceRes, error) {
	if _, err := requireCapability(ctx, galleryauthz.CapabilityClassificationGovern); err != nil {
		return nil, err
	}
	preview, err := c.service.PreviewClassificationGovernance(ctx, req.ClassificationGovernancePreviewInput)
	if err != nil {
		return nil, err
	}
	return &v1.PreviewClassificationGovernanceRes{Preview: *preview}, nil
}

func (c *Admin) ExecuteClassificationGovernance(ctx context.Context, req *v1.ExecuteClassificationGovernanceReq) (*v1.ExecuteClassificationGovernanceRes, error) {
	operator, err := requireCapability(ctx, galleryauthz.CapabilityClassificationGovern)
	if err != nil {
		return nil, err
	}
	execution, err := c.service.ExecuteClassificationGovernance(ctx, operator, req.ClassificationGovernanceExecuteInput)
	if err != nil {
		return nil, err
	}
	return &v1.ExecuteClassificationGovernanceRes{Execution: *execution}, nil
}

func (c *Admin) ListSubmissionReviews(ctx context.Context, req *v1.ListSubmissionReviewsReq) (*v1.ListSubmissionReviewsRes, error) {
	if _, err := requireCapability(ctx, galleryauthz.CapabilitySubmissionRead); err != nil {
		return nil, err
	}
	page, err := c.service.ReviewQueue(ctx, model.AdminSubmissionQuery{
		Search: req.Q, SortBy: req.SortBy, SortOrder: req.SortOrder, Page: req.Page, PageSize: req.Size,
		ProcessingState: req.ProcessingState, ReviewState: req.ReviewState,
		SafetyState: req.SafetyState, Outcome: req.Outcome,
	})
	if err != nil {
		return nil, err
	}
	return &v1.ListSubmissionReviewsRes{AdminSubmissionPage: *page}, nil
}

func (c *Admin) ReviewSubmission(ctx context.Context, req *v1.ReviewSubmissionReq) (*v1.ReviewSubmissionRes, error) {
	operator, err := requireCapability(ctx, galleryauthz.CapabilitySubmissionReview)
	if err != nil {
		return nil, err
	}
	value, err := c.service.ReviewSubmission(ctx, operator, req.SubmissionID, req.SubmissionReviewInput)
	if err != nil {
		return nil, err
	}
	return &v1.ReviewSubmissionRes{Submission: *value}, nil
}

func (c *Admin) BulkReviewSubmissions(ctx context.Context, req *v1.BulkReviewSubmissionsReq) (*v1.BulkReviewSubmissionsRes, error) {
	operator, err := requireCapability(ctx, galleryauthz.CapabilitySubmissionReview)
	if err != nil {
		return nil, err
	}
	results, err := c.service.BulkReviewSubmissions(ctx, operator, req.BulkSubmissionReviewInput)
	if err != nil {
		return nil, err
	}
	return &v1.BulkReviewSubmissionsRes{Results: submissionBatch(ctx, results)}, nil
}

func (c *Admin) PreviewSubmission(ctx context.Context, req *v1.PreviewSubmissionReq) (*v1.PreviewSubmissionRes, error) {
	if _, err := requireCapability(ctx, galleryauthz.CapabilitySubmissionRead); err != nil {
		return nil, err
	}
	previewURL, err := c.service.SubmissionPreviewURL(ctx, req.SubmissionID)
	if err != nil {
		return nil, err
	}
	return &v1.PreviewSubmissionRes{URL: previewURL}, nil
}

func (c *Admin) HideImage(ctx context.Context, req *v1.HideImageReq) (*v1.HideImageRes, error) {
	operator, err := requireCapability(ctx, galleryauthz.CapabilityImageHide)
	if err != nil {
		return nil, err
	}
	if err := c.service.HideImage(ctx, operator, req.ImageID, req.Reason); err != nil {
		return nil, err
	}
	writeSuccess(ctx, 204, "")
	return &v1.HideImageRes{}, nil
}

func (c *Admin) ListAdminImages(ctx context.Context, req *v1.ListAdminImagesReq) (*v1.ListAdminImagesRes, error) {
	if _, err := requireCapability(ctx, galleryauthz.CapabilityImageRead); err != nil {
		return nil, err
	}
	page, err := c.service.AdminImages(ctx, model.AdminImageQuery{
		Search: req.Q, SortBy: req.SortBy, SortOrder: req.SortOrder, Page: req.Page, PageSize: req.Size,
		ProcessingState: req.ProcessingState, ReviewState: req.ReviewState,
		PublicationState: req.PublicationState, SafetyState: req.SafetyState,
		CategoryID: req.CategoryID, FacetValueID: req.FacetValueID,
	})
	if err != nil {
		return nil, err
	}
	return &v1.ListAdminImagesRes{AdminImagePage: *page}, nil
}

func (c *Admin) GetAdminImage(ctx context.Context, req *v1.GetAdminImageReq) (*v1.GetAdminImageRes, error) {
	if _, err := requireCapability(ctx, galleryauthz.CapabilityImageRead); err != nil {
		return nil, err
	}
	value, err := c.service.AdminImage(ctx, req.ImageID)
	if err != nil {
		return nil, err
	}
	return &v1.GetAdminImageRes{Image: *value}, nil
}

func (c *Admin) UpdateAdminImage(ctx context.Context, req *v1.UpdateAdminImageReq) (*v1.UpdateAdminImageRes, error) {
	operator, err := requireCapability(ctx, galleryauthz.CapabilityImageUpdate)
	if err != nil {
		return nil, err
	}
	req.Operator = operator
	if req.PublicationState == "published" {
		if _, err := requireCapability(ctx, galleryauthz.CapabilitySubmissionReview); err != nil {
			return nil, err
		}
	} else if req.PublicationState == "hidden" {
		if _, err := requireCapability(ctx, galleryauthz.CapabilityImageHide); err != nil {
			return nil, err
		}
	}
	value, err := c.service.UpdateAdminImage(ctx, req.ImageID, req.AdminImageUpdateInput)
	if err != nil {
		return nil, err
	}
	return &v1.UpdateAdminImageRes{Image: *value}, nil
}

func (c *Admin) DeleteAdminImage(ctx context.Context, req *v1.DeleteAdminImageReq) (*v1.DeleteAdminImageRes, error) {
	operator, err := requireCapability(ctx, galleryauthz.CapabilityImageHide)
	if err != nil {
		return nil, err
	}
	if err := c.service.DeleteAdminImage(ctx, operator, req.ImageID, req.AdminImageDeleteInput); err != nil {
		return nil, err
	}
	writeSuccess(ctx, 204, "")
	return &v1.DeleteAdminImageRes{}, nil
}

func (c *Admin) BulkHideImages(ctx context.Context, req *v1.BulkHideImagesReq) (*v1.BulkHideImagesRes, error) {
	operator, err := requireCapability(ctx, galleryauthz.CapabilityImageHide)
	if err != nil {
		return nil, err
	}
	return &v1.BulkHideImagesRes{Results: imageBatch(ctx, c.service.BulkHideImages(ctx, operator, req.BulkImageHideInput))}, nil
}

func (c *Admin) BulkImages(ctx context.Context, req *v1.BulkImagesReq) (*v1.BulkImagesRes, error) {
	capability := galleryauthz.CapabilityImageUpdate
	if strings.TrimSpace(req.Action) == "hide" {
		capability = galleryauthz.CapabilityImageHide
	}
	operator, err := requireCapability(ctx, capability)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.Action) == "publish" {
		if _, err := requireCapability(ctx, galleryauthz.CapabilitySubmissionReview); err != nil {
			return nil, err
		}
	}
	return &v1.BulkImagesRes{Results: imageBatch(ctx, c.service.BulkImages(ctx, operator, req.BulkImageActionInput))}, nil
}

func (c *Admin) ListCases(ctx context.Context, req *v1.ListCasesReq) (*v1.ListCasesRes, error) {
	if _, err := requireCapability(ctx, galleryauthz.CapabilityCaseRead); err != nil {
		return nil, err
	}
	page, err := c.service.Cases(ctx, model.AdminCaseQuery{
		Search: req.Q, SortBy: req.SortBy, SortOrder: req.SortOrder, Status: req.Status, Kind: req.Kind, Page: req.Page, PageSize: req.Size,
	})
	if err != nil {
		return nil, err
	}
	return &v1.ListCasesRes{AdminCasePage: *page}, nil
}

func (c *Admin) ResolveCase(ctx context.Context, req *v1.ResolveCaseReq) (*v1.ResolveCaseRes, error) {
	operator, err := requireCapability(ctx, galleryauthz.CapabilityCaseResolve)
	if err != nil {
		return nil, err
	}
	if req.ApplyMetadata {
		if _, err := requireCapability(ctx, galleryauthz.CapabilityImageUpdate); err != nil {
			return nil, err
		}
	}
	value, err := c.service.ResolveCase(ctx, operator, req.CaseID, req.CaseResolutionInput)
	if err != nil {
		return nil, err
	}
	return &v1.ResolveCaseRes{Case: *value}, nil
}

func (c *Admin) CreateEditorialCollection(ctx context.Context, req *v1.CreateEditorialCollectionReq) (*v1.CreateEditorialCollectionRes, error) {
	operator, err := requireCapability(ctx, galleryauthz.CapabilityCollectionManage)
	if err != nil {
		return nil, err
	}
	value, err := c.service.CreateEditorialCollection(ctx, operator, req.EditorialCollectionInput)
	if err != nil {
		return nil, err
	}
	writeSuccess(ctx, 201, "/api/v1/gallery/admin/collections/"+value.ID)
	return &v1.CreateEditorialCollectionRes{Collection: *value}, nil
}

func (c *Admin) ListEditorialCollections(ctx context.Context, _ *v1.ListEditorialCollectionsReq) (*v1.ListEditorialCollectionsRes, error) {
	if _, err := requireCapability(ctx, galleryauthz.CapabilityCollectionRead); err != nil {
		return nil, err
	}
	values, err := c.service.AdminCollections(ctx)
	return &v1.ListEditorialCollectionsRes{Collections: itemsOrEmpty(values)}, err
}

func (c *Admin) GetEditorialCollection(ctx context.Context, req *v1.GetEditorialCollectionReq) (*v1.GetEditorialCollectionRes, error) {
	if _, err := requireCapability(ctx, galleryauthz.CapabilityCollectionRead); err != nil {
		return nil, err
	}
	value, err := c.service.AdminCollection(ctx, req.CollectionID, req.Page, req.Size)
	if err != nil {
		return nil, err
	}
	return &v1.GetEditorialCollectionRes{Collection: *value}, nil
}

func (c *Admin) UpdateEditorialCollection(ctx context.Context, req *v1.UpdateEditorialCollectionReq) (*v1.UpdateEditorialCollectionRes, error) {
	if _, err := requireCapability(ctx, galleryauthz.CapabilityCollectionManage); err != nil {
		return nil, err
	}
	value, err := c.service.UpdateEditorialCollection(ctx, req.CollectionID, req.EditorialCollectionUpdateInput)
	if err != nil {
		return nil, err
	}
	return &v1.UpdateEditorialCollectionRes{Collection: *value}, nil
}

func (c *Admin) MutateEditorialMembers(ctx context.Context, req *v1.MutateEditorialMembersReq) (*v1.MutateEditorialMembersRes, error) {
	if _, err := requireCapability(ctx, galleryauthz.CapabilityCollectionManage); err != nil {
		return nil, err
	}
	value, err := c.service.MutateEditorialMembers(ctx, req.CollectionID, req.MemberMutationInput)
	if err != nil {
		return nil, err
	}
	return &v1.MutateEditorialMembersRes{Collection: *value}, nil
}

func (c *Admin) ReorderEditorialMembers(ctx context.Context, req *v1.ReorderEditorialMembersReq) (*v1.ReorderEditorialMembersRes, error) {
	if _, err := requireCapability(ctx, galleryauthz.CapabilityCollectionManage); err != nil {
		return nil, err
	}
	value, err := c.service.ReorderEditorialMembers(ctx, req.CollectionID, req.EditorialCollectionOrderInput)
	if err != nil {
		return nil, err
	}
	return &v1.ReorderEditorialMembersRes{Collection: *value}, nil
}

func claimBool(value any) bool {
	if parsed, ok := value.(bool); ok {
		return parsed
	}
	return strings.EqualFold(strings.TrimSpace(valueString(value)), "true")
}

func valueString(value any) string {
	if value == nil {
		return ""
	}
	if parsed, ok := value.(string); ok {
		return parsed
	}
	return ""
}
