package model

import (
	"github.com/yueli-official/foundation/go/problem"
	"time"

	"github.com/gogf/gf/v2/os/gtime"
)

type SiteSettings struct {
	Name                string                `json:"name" orm:"name"`
	Title               string                `json:"title" orm:"title"`
	Description         string                `json:"description" orm:"description"`
	SearchPlaceholder   string                `json:"searchPlaceholder" orm:"search_placeholder"`
	FooterTagline       string                `json:"footerTagline" orm:"footer_tagline"`
	RandomBatchSize     int                   `json:"randomBatchSize" orm:"random_batch_size"`
	RandomCandidateSize int                   `json:"randomCandidateSize" orm:"random_candidate_size"`
	HomeSections        []HomeSectionSettings `json:"homeSections" orm:"-"`
	Appearance          GalleryAppearance     `json:"appearance" orm:"-"`
	SubmissionPolicy    SubmissionPolicy      `json:"submissionPolicy" orm:"-"`
}

type SubmissionPolicy struct {
	Mode            string `json:"mode" orm:"submission_mode"`
	GuestDailyLimit int    `json:"guestDailyLimit" orm:"guest_submission_daily_limit"`
	UserDailyLimit  int    `json:"userDailyLimit" orm:"user_submission_daily_limit"`
	AdminDailyLimit int    `json:"adminDailyLimit" orm:"admin_submission_daily_limit"`
}

func (policy SubmissionPolicy) DailyLimit(kind string, administrator bool) int {
	switch {
	case kind == "user" && administrator:
		return policy.AdminDailyLimit
	case kind == "user" && (policy.Mode == "guest" || policy.Mode == "user"):
		return policy.UserDailyLimit
	case kind == "guest" && policy.Mode == "guest":
		return policy.GuestDailyLimit
	default:
		return 0
	}
}

type HomeSectionSettings struct {
	Key         string `json:"key" orm:"section_key"`
	Enabled     bool   `json:"enabled" orm:"enabled"`
	Position    int    `json:"position" orm:"position"`
	Title       string `json:"title" orm:"title"`
	ActionLabel string `json:"actionLabel" orm:"action_label"`
	ItemLimit   int    `json:"itemLimit" orm:"item_limit"`
}

type SiteSettingsUpdateInput struct {
	SubmissionPolicy    *SubmissionPolicy     `json:"submissionPolicy,omitempty"`
	Appearance          *GalleryAppearance    `json:"appearance"`
	Name                string                `json:"name"`
	Title               string                `json:"title"`
	Description         string                `json:"description"`
	SearchPlaceholder   string                `json:"searchPlaceholder"`
	FooterTagline       string                `json:"footerTagline"`
	RandomCandidateSize int                   `json:"randomCandidateSize"`
	HomeSections        []HomeSectionSettings `json:"homeSections"`
}

type Metrics struct {
	Views     int64 `json:"views" orm:"view_count"`
	Favorites int64 `json:"favorites" orm:"favorite_count"`
}

type ImageCard struct {
	PublicID            string         `json:"publicId" orm:"public_id"`
	Delivery            *MediaDelivery `json:"delivery,omitempty" orm:"-"`
	ID                  string         `json:"id" orm:"id"`
	AssetID             string         `json:"assetId" orm:"asset_id"`
	Title               string         `json:"title" orm:"title"`
	AltText             string         `json:"altText" orm:"alt_text"`
	Width               int            `json:"width" orm:"width"`
	Height              int            `json:"height" orm:"height"`
	DominantColor       string         `json:"dominantColor" orm:"dominant_color"`
	PrimaryCategory     string         `json:"primaryCategory" orm:"primary_category"`
	PrimaryCategorySlug string         `json:"primaryCategorySlug" orm:"primary_category_slug"`
	PublishedAt         *gtime.Time    `json:"publishedAt" orm:"published_at"`
	UpdatedAt           *gtime.Time    `json:"updatedAt" orm:"updated_at"`
	Metrics             Metrics        `json:"metrics" orm:"-"`
	ViewCount           int64          `json:"-" orm:"view_count"`
	FavoriteCount       int64          `json:"-" orm:"favorite_count"`
}

type ImagePublicationCandidate struct {
	ID      string `orm:"id"`
	AssetID string `orm:"asset_id"`
	Title   string `orm:"title"`
}

type ImageDetail struct {
	ImageCard
	Description string                 `json:"description" orm:"description"`
	SourceURL   string                 `json:"sourceUrl" orm:"source_url"`
	FocusX      float64                `json:"focusX" orm:"focus_x"`
	FocusY      float64                `json:"focusY" orm:"focus_y"`
	Tags        []string               `json:"tags" orm:"-"`
	Facets      []FacetValueAssignment `json:"facets" orm:"-"`
	Favorited   bool                   `json:"favorited" orm:"-"`
}

type RelatedImageReason struct {
	Kind  string `json:"kind"`
	Label string `json:"label"`
}

type RelatedImage struct {
	ImageCard
	Reasons []RelatedImageReason `json:"reasons" orm:"-"`
}

type ImageQuery struct {
	Orientation           string
	MinLongEdge           int
	MatchAll              bool
	RequiredFacetGroups   []ImageFacetMatchGroup
	ConjunctiveFacetOwner string
	OmitFacetOwner        string
	Search                string
	Sort                  string
	Page                  int
	PageSize              int
	CategoryRefs          []string
	FacetRefs             []string
	Tag                   string
}

type ImageFacetMatchGroup struct {
	OwnerID  string
	ValueIDs []string
}

type ImagePage struct {
	Items       []ImageCard                `json:"items"`
	Page        int                        `json:"page"`
	PageSize    int                        `json:"size"`
	Total       int                        `json:"total"`
	TotalPages  int                        `json:"-"`
	Diagnostics []ClassificationDiagnostic `json:"diagnostics"`
	Categories  []ClassificationNode       `json:"categories"`
	Facets      []ClassificationFacet      `json:"facets"`
	Tags        []TagCandidate             `json:"tags"`
}

type AdminImage struct {
	ImageCard
	PrimaryCategoryID    string                 `json:"primaryCategoryId" orm:"primary_category_id"`
	Description          string                 `json:"description" orm:"description"`
	SourceURL            string                 `json:"sourceUrl" orm:"source_url"`
	ProcessingState      string                 `json:"processingState" orm:"processing_state"`
	ReviewState          string                 `json:"reviewState" orm:"review_state"`
	PublicationState     string                 `json:"publicationState" orm:"publication_state"`
	SafetyState          string                 `json:"safetyState" orm:"safety_state"`
	PublicRenditionReady bool                   `json:"publicRenditionReady" orm:"public_rendition_ready"`
	Facets               []FacetValueAssignment `json:"facets" orm:"-"`
	Tags                 []AdminImageTag        `json:"tags" orm:"-"`
	CreatedAt            *gtime.Time            `json:"createdAt" orm:"created_at"`
	UpdatedAt            *time.Time             `json:"updatedAt" orm:"updated_at"`
}

type AdminImageTag struct {
	ID   string `json:"id" orm:"id"`
	Name string `json:"name" orm:"name"`
}

type AdminImageQuery struct {
	Search           string
	SortBy           string
	SortOrder        string
	Page             int
	PageSize         int
	ProcessingState  string
	ReviewState      string
	PublicationState string
	SafetyState      string
	CategoryID       string
	FacetValueID     string
}

type AdminImagePage struct {
	Items      []AdminImage   `json:"items"`
	Page       int            `json:"page"`
	PageSize   int            `json:"size"`
	Total      int            `json:"total"`
	TotalPages int            `json:"-"`
	Counts     map[string]int `json:"counts"`
}

type AdminImageUpdateInput struct {
	MetadataCaseID      string                         `json:"-"`
	MetadataCaseVersion string                         `json:"-"`
	MetadataCaseNote    string                         `json:"-"`
	PublicationState    string                         `json:"publicationState,omitempty"`
	PublicationReady    bool                           `json:"-"`
	Operator            string                         `json:"-"`
	ExpectedUpdatedAt   string                         `json:"expectedUpdatedAt"`
	Title               string                         `json:"title"`
	Description         string                         `json:"description"`
	AltText             string                         `json:"altText"`
	SourceURL           string                         `json:"sourceUrl"`
	Classification      *AdminImageClassificationInput `json:"classification,omitempty"`
}

type AdminImageDeleteInput struct {
	ExpectedUpdatedAt string `json:"expectedUpdatedAt"`
}

type AdminImageClassificationInput struct {
	CatalogRevision   uint64   `json:"-"`
	PrimaryCategoryID string   `json:"primaryCategoryId"`
	FacetValueIDs     []string `json:"facetValueIds"`
	TagIDs            []string `json:"tagIds"`
}

type BulkImageHideInput struct {
	ImageIDs []string `json:"imageIds"`
	Reason   string   `json:"reason"`
}

type BulkImageActionInput struct {
	ImageIDs          []string `json:"imageIds"`
	Action            string   `json:"action"`
	Reason            string   `json:"reason"`
	PrimaryCategoryID string   `json:"primaryCategoryId"`
}

type BulkImageActionResult struct {
	ImageID string           `json:"imageId"`
	Success bool             `json:"success"`
	Cause   error            `json:"-"`
	Failure *problem.Problem `json:"failure,omitempty"`
}

type ClassificationDiagnostic struct {
	Code      string            `json:"code"`
	Path      []string          `json:"path"`
	Reference string            `json:"reference,omitempty"`
	Params    map[string]string `json:"params,omitempty"`
}

type SpotlightCharacter struct {
	ID       string `json:"id" orm:"id"`
	Position int    `json:"position" orm:"position"`
	Name     string `json:"name" orm:"name"`
	Series   string `json:"series" orm:"series"`
	Faction  string `json:"faction" orm:"faction"`
	ImageURL string `json:"imageUrl" orm:"image_url"`
	ThumbURL string `json:"thumbUrl" orm:"thumb_url"`
	Accent   string `json:"accent" orm:"accent"`
	Wash     string `json:"wash" orm:"wash"`
	Enabled  bool   `json:"enabled" orm:"enabled"`
}

type CategoryCover struct {
	CategorySlug string `json:"categorySlug" orm:"category_slug"`
	CategoryName string `json:"categoryName" orm:"category_name"`
	ImageURL     string `json:"imageUrl" orm:"image_url"`
	ThumbURL     string `json:"thumbUrl" orm:"thumb_url"`
	Accent       string `json:"accent" orm:"accent"`
}

type HomePresentation struct {
	Spotlight  []SpotlightCharacter `json:"spotlight"`
	Categories []CategoryCover      `json:"categories"`
}

type HomePresentationUpdateInput struct {
	Spotlight  []SpotlightCharacter `json:"spotlight"`
	Categories []CategoryCover      `json:"categories"`
}

type Discovery struct {
	Site       SiteSettings          `json:"site"`
	Seed       string                `json:"seed"`
	Images     []ImageCard           `json:"images"`
	Categories []ClassificationNode  `json:"categories"`
	Facets     []ClassificationFacet `json:"facets"`
	Tags       []TagCandidate        `json:"tags"`
	Spotlight  []SpotlightCharacter  `json:"spotlight"`
}

type SubmissionOptions struct {
	Categories []ClassificationNode  `json:"categories"`
	Facets     []ClassificationFacet `json:"facets"`
}

type ClassificationNode struct {
	ID          string `json:"id"`
	ParentID    string `json:"parentId,omitempty"`
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Count       int64  `json:"count"`
	Selected    bool   `json:"selected"`
	CoverURL    string `json:"coverUrl,omitempty"`
	CoverThumb  string `json:"coverThumbUrl,omitempty"`
	CoverAccent string `json:"coverAccent,omitempty"`
}

type ClassificationFacet struct {
	MinValues int                  `json:"minValues"`
	MaxValues int                  `json:"maxValues"`
	ID        string               `json:"id"`
	Slug      string               `json:"slug"`
	Name      string               `json:"name"`
	Values    []ClassificationNode `json:"values"`
}

type TagCandidate struct {
	ID       string `json:"id" orm:"id"`
	Slug     string `json:"slug" orm:"slug"`
	Name     string `json:"name" orm:"name"`
	Count    int64  `json:"count" orm:"count"`
	Selected bool   `json:"selected" orm:"-"`
}

type Collection struct {
	CoverDelivery  *MediaDelivery `json:"coverDelivery,omitempty" orm:"-"`
	ID             string         `json:"id" orm:"id"`
	Kind           string         `json:"kind" orm:"kind"`
	ResourceKind   string         `json:"resourceKind" orm:"resource_kind"`
	OwnerKind      string         `json:"ownerKind" orm:"owner_kind"`
	OwnerID        string         `json:"-" orm:"owner_id"`
	Visibility     string         `json:"visibility" orm:"visibility"`
	Name           string         `json:"name" orm:"name"`
	Description    string         `json:"description" orm:"description"`
	Version        int64          `json:"version" orm:"version"`
	Slug           string         `json:"slug,omitempty" orm:"slug"`
	CoverImageID   string         `json:"coverImageId,omitempty" orm:"cover_image_id"`
	CoverAssetID   string         `json:"coverAssetId,omitempty" orm:"cover_asset_id"`
	CoverAltText   string         `json:"coverAltText,omitempty" orm:"cover_alt_text"`
	CoverWidth     int            `json:"coverWidth,omitempty" orm:"cover_width"`
	CoverHeight    int            `json:"coverHeight,omitempty" orm:"cover_height"`
	CoverColor     string         `json:"coverColor,omitempty" orm:"cover_color"`
	SEOTitle       string         `json:"seoTitle,omitempty" orm:"seo_title"`
	SEODescription string         `json:"seoDescription,omitempty" orm:"seo_description"`
	ItemCount      int            `json:"itemCount" orm:"item_count"`
	CreatedAt      *gtime.Time    `json:"createdAt" orm:"created_at"`
	UpdatedAt      *gtime.Time    `json:"updatedAt" orm:"updated_at"`
}

type CollectionDetail struct {
	Collection
	Images     []ImageCard `json:"items"`
	Total      int         `json:"total"`
	Page       int         `json:"page"`
	PageSize   int         `json:"size"`
	TotalPages int         `json:"-"`
}

type EditorialCollectionInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Slug        string `json:"slug"`
	Visibility  string `json:"visibility"`
}

type EditorialCollectionUpdateInput struct {
	Version        int64  `json:"version"`
	Name           string `json:"name"`
	Description    string `json:"description"`
	Slug           string `json:"slug"`
	Visibility     string `json:"visibility"`
	CoverImageID   string `json:"coverImageId"`
	SEOTitle       string `json:"seoTitle"`
	SEODescription string `json:"seoDescription"`
}

type EditorialCollectionOrderInput struct {
	Version  int64    `json:"version"`
	ImageIDs []string `json:"imageIds"`
}

type MemberMutationInput struct {
	Version int64    `json:"version"`
	Add     []string `json:"add"`
	Remove  []string `json:"remove"`
}

type Subject struct {
	Kind     string
	ID       string
	Verified bool
	Bearer   string
}

type SubmissionInput struct {
	AssetID           string              `json:"assetId"`
	Title             string              `json:"title"`
	Description       string              `json:"description"`
	SourceURL         string              `json:"sourceUrl"`
	AltText           string              `json:"altText"`
	CategoryIDs       []string            `json:"categoryIds"`
	PrimaryCategoryID string              `json:"primaryCategoryId"`
	Tags              []string            `json:"tags"`
	Facets            []FacetSelection    `json:"facets"`
	Classification    ClassificationWrite `json:"-"`
}

type MySubmissionQuery struct {
	Page            int
	PageSize        int
	Outcome         string
	ProcessingState string
	ReviewState     string
}

type FacetSelection struct {
	FacetID  string   `json:"facetId"`
	ValueIDs []string `json:"valueIds"`
}

type CategoryAssignment struct {
	CategoryID string
}

type FacetValueAssignment struct {
	FacetID string `json:"facetId" orm:"facet_id"`
	ValueID string `json:"valueId" orm:"value_id"`
}

type TagAssignment struct {
	TagID string
}

type TagProposalInput struct {
	LookupKey    string
	DisplayValue string
}

type TagCreationInput struct {
	LookupKey    string
	DisplayValue string
}

type ClassificationWrite struct {
	CatalogRevision   uint64
	Categories        []CategoryAssignment
	PrimaryCategoryID string
	Facets            []FacetValueAssignment
	Tags              []TagAssignment
	TagProposals      []TagProposalInput
	TagCreations      []TagCreationInput
}

type ClassificationChildMove struct {
	ChildID  string `json:"childId"`
	ParentID string `json:"parentId"`
}

type ClassificationGovernanceCommand struct {
	Operation        string                    `json:"operation"`
	Kind             string                    `json:"kind"`
	ID               string                    `json:"id"`
	TargetID         string                    `json:"targetId"`
	ParentID         string                    `json:"parentId"`
	Status           string                    `json:"status"`
	ChildPlan        []ClassificationChildMove `json:"childPlan"`
	DeleteAllRelated bool                      `json:"deleteAllRelated"`
}

type ClassificationGovernancePreviewInput struct {
	Command ClassificationGovernanceCommand `json:"command"`
}

type ClassificationGovernanceExecuteInput struct {
	Command                 ClassificationGovernanceCommand `json:"command"`
	ExpectedCatalogRevision uint64                          `json:"expectedCatalogRevision"`
	ExpectedRequestToken    string                          `json:"expectedRequestToken"`
	ExpectedImpactToken     string                          `json:"expectedImpactToken"`
}

type ClassificationGovernanceDiagnostic struct {
	Code      string            `json:"code"`
	Path      []string          `json:"path"`
	Reference string            `json:"reference"`
	Params    map[string]string `json:"params"`
}

type ClassificationGovernanceStep struct {
	Kind          string `json:"kind"`
	IdentityKind  string `json:"identityKind"`
	SourceID      string `json:"sourceId"`
	TargetID      string `json:"targetId"`
	ParentID      string `json:"parentId"`
	Status        string `json:"status"`
	AffectedCount int64  `json:"affectedCount"`
}

type ClassificationGovernancePlan struct {
	ExpectedCatalogRevision uint64                         `json:"expectedCatalogRevision"`
	ExpectedRequestToken    string                         `json:"expectedRequestToken"`
	ExpectedImpactToken     string                         `json:"expectedImpactToken"`
	Steps                   []ClassificationGovernanceStep `json:"steps"`
}

type ClassificationGovernancePreview struct {
	CatalogRevision uint64                               `json:"catalogRevision"`
	Outcome         string                               `json:"outcome"`
	Diagnostics     []ClassificationGovernanceDiagnostic `json:"diagnostics"`
	Plan            ClassificationGovernancePlan         `json:"plan"`
}

type ClassificationGovernanceExecution struct {
	Applied         bool   `json:"applied"`
	CatalogRevision uint64 `json:"catalogRevision"`
}

type ClassificationIdentityCreateInput struct {
	Visual   *ClassificationPresentation `json:"visual,omitempty"`
	Kind     string                      `json:"kind"`
	Name     string                      `json:"name"`
	Slug     string                      `json:"slug"`
	ParentID string                      `json:"parentId"`
	FacetID  string                      `json:"facetId"`
}

type ClassificationIdentityUpdateInput struct {
	Visual *ClassificationPresentation `json:"visual,omitempty"`
	Kind   string                      `json:"kind"`
	Name   string                      `json:"name"`
	Slug   string                      `json:"slug"`
}

type ClassificationIdentityCreateResult struct {
	ID              string `json:"id"`
	CatalogRevision uint64 `json:"catalogRevision"`
}

type ClassificationCatalogNode struct {
	Visual            *ClassificationPresentation `json:"visual,omitempty"`
	ID                string                      `json:"id"`
	ParentID          string                      `json:"parentId"`
	Slug              string                      `json:"slug"`
	Name              string                      `json:"name"`
	Status            string                      `json:"status"`
	EditorialPosition *int                        `json:"editorialPosition"`
	ReplacementID     string                      `json:"replacementId"`
}

type ClassificationCatalogFacet struct {
	Visual            *ClassificationPresentation `json:"visual,omitempty"`
	ID                string                      `json:"id"`
	Slug              string                      `json:"slug"`
	Name              string                      `json:"name"`
	Status            string                      `json:"status"`
	EditorialPosition *int                        `json:"editorialPosition"`
	ReplacementID     string                      `json:"replacementId"`
	Values            []ClassificationCatalogNode `json:"values"`
}

type ClassificationCatalog struct {
	Revision   uint64                       `json:"revision"`
	Categories []ClassificationCatalogNode  `json:"categories"`
	Facets     []ClassificationCatalogFacet `json:"facets"`
}

type ClassificationTagCursor struct {
	Name string
	ID   string
}

type ClassificationTag struct {
	Visual          *ClassificationPresentation `json:"visual,omitempty" orm:"-"`
	ID              string                      `json:"id" orm:"id"`
	Name            string                      `json:"name" orm:"name"`
	Slug            string                      `json:"slug" orm:"slug"`
	Status          string                      `json:"status" orm:"status"`
	ReplacementID   string                      `json:"replacementId" orm:"replacement_id"`
	AssignmentCount int64                       `json:"assignmentCount" orm:"assignment_count"`
	AliasCount      int64                       `json:"aliasCount" orm:"alias_count"`
}

type ClassificationTagPage struct {
	Items      []ClassificationTag `json:"items"`
	NextCursor string              `json:"nextCursor,omitempty"`
}

type ClassificationTagProposal struct {
	ImagePublicID string      `json:"imagePublicId,omitempty" orm:"image_public_id"`
	ID            string      `json:"id" orm:"id"`
	SubmissionID  string      `json:"submissionId" orm:"submission_id"`
	ImageID       string      `json:"imageId" orm:"image_id"`
	ImageTitle    string      `json:"imageTitle" orm:"image_title"`
	ProposerID    string      `json:"proposerId" orm:"proposer_id"`
	ProposerKind  string      `json:"proposerKind" orm:"proposer_kind"`
	InputValue    string      `json:"inputValue" orm:"input_value"`
	LookupKey     string      `json:"lookupKey" orm:"lookup_key"`
	Status        string      `json:"status" orm:"status"`
	ResolvedTagID string      `json:"resolvedTagId" orm:"resolved_tag_id"`
	CreatedAt     *gtime.Time `json:"createdAt" orm:"created_at"`
	ReviewedAt    *gtime.Time `json:"reviewedAt" orm:"reviewed_at"`
}

type ClassificationTagProposalReviewInput struct {
	Decision    string `json:"decision"`
	TargetTagID string `json:"targetTagId"`
}

type Submission struct {
	ImagePublicID     string      `json:"imagePublicId,omitempty" orm:"image_public_id"`
	ID                string      `json:"id" orm:"id"`
	SubjectKind       string      `json:"-" orm:"subject_kind"`
	SubjectID         string      `json:"-" orm:"subject_id"`
	AssetID           string      `json:"assetId" orm:"asset_id"`
	ImageID           string      `json:"imageId" orm:"image_id"`
	Title             string      `json:"title" orm:"title"`
	Description       string      `json:"description" orm:"description"`
	SourceURL         string      `json:"sourceUrl" orm:"source_url"`
	AltText           string      `json:"altText" orm:"alt_text"`
	PrimaryCategoryID string      `json:"primaryCategoryId" orm:"primary_category_id"`
	ProcessingState   string      `json:"processingState" orm:"processing_state"`
	ReviewState       string      `json:"reviewState" orm:"review_state"`
	SafetyState       string      `json:"safetyState" orm:"safety_state"`
	Outcome           string      `json:"outcome" orm:"outcome"`
	FailureCode       string      `json:"failureCode" orm:"failure_code"`
	ReviewNote        string      `json:"reviewNote" orm:"review_note"`
	CreatedAt         *gtime.Time `json:"createdAt" orm:"created_at"`
	UpdatedAt         *gtime.Time `json:"updatedAt" orm:"updated_at"`
}

type SubmissionAssetFacts struct {
	PreviewURL  string
	ContentHash string
	Mime        string
	Width       int
	Height      int
}

type AdminSubmissionQuery struct {
	Search          string
	SortBy          string
	SortOrder       string
	Page            int
	PageSize        int
	ProcessingState string
	ReviewState     string
	SafetyState     string
	Outcome         string
}

type AdminSubmissionPage struct {
	Items      []Submission `json:"items"`
	Page       int          `json:"page"`
	PageSize   int          `json:"size"`
	Total      int          `json:"total"`
	TotalPages int          `json:"-"`
}

type SubmissionReviewInput struct {
	Decision string `json:"decision"`
	Note     string `json:"note"`
}

type BulkSubmissionReviewInput struct {
	SubmissionIDs []string `json:"submissionIds"`
	Decision      string   `json:"decision"`
	Note          string   `json:"note"`
}

type BulkSubmissionReviewResult struct {
	SubmissionID string           `json:"submissionId"`
	Success      bool             `json:"success"`
	Cause        error            `json:"-"`
	Failure      *problem.Problem `json:"failure,omitempty"`
}

type CaseInput struct {
	ProposedMetadata  *ImageMetadataCorrectionInput `json:"proposedMetadata,omitempty"`
	Kind              string                        `json:"kind"`
	Reason            string                        `json:"reason"`
	Description       string                        `json:"description"`
	ProposedSourceURL string                        `json:"proposedSourceUrl"`
}

type Case struct {
	ProposedMetadata     *ImageMetadataCorrectionInput `json:"proposedMetadata,omitempty" orm:"-"`
	ProposedMetadataJSON string                        `json:"-" orm:"proposed_metadata_json"`
	ImagePublicID        string                        `json:"imagePublicId,omitempty" orm:"image_public_id"`
	ID                   string                        `json:"id" orm:"id"`
	ImageID              string                        `json:"imageId" orm:"image_id"`
	SubmissionID         string                        `json:"submissionId" orm:"submission_id"`
	Kind                 string                        `json:"kind" orm:"kind"`
	Status               string                        `json:"status" orm:"status"`
	Reason               string                        `json:"reason" orm:"reason"`
	Description          string                        `json:"description" orm:"description"`
	ProposedSourceURL    string                        `json:"proposedSourceUrl" orm:"proposed_source_url"`
	ResolutionNote       string                        `json:"resolutionNote" orm:"resolution_note"`
	CreatedAt            *gtime.Time                   `json:"createdAt" orm:"created_at"`
	UpdatedAt            *time.Time                    `json:"updatedAt" orm:"updated_at"`
}

type AdminCaseQuery struct {
	Search    string
	SortBy    string
	SortOrder string
	Page      int
	PageSize  int
	Status    string
	Kind      string
}

type AdminCasePage struct {
	Items      []Case `json:"items"`
	Page       int    `json:"page"`
	PageSize   int    `json:"size"`
	Total      int    `json:"total"`
	TotalPages int    `json:"-"`
}

type CaseResolutionInput struct {
	ApplyMetadata     bool   `json:"applyMetadata,omitempty"`
	ExpectedUpdatedAt string `json:"expectedUpdatedAt"`
	Status            string `json:"status"`
	Note              string `json:"note"`
}

type ImageMetadataCorrectionInput struct {
	ExpectedImageUpdatedAt string                              `json:"expectedImageUpdatedAt"`
	Title                  *string                             `json:"title,omitempty"`
	Description            *string                             `json:"description,omitempty"`
	AltText                *string                             `json:"altText,omitempty"`
	SourceURL              *string                             `json:"sourceUrl,omitempty"`
	Classification         *ImageClassificationCorrectionInput `json:"classification,omitempty"`
}

type ImageClassificationCorrectionInput struct {
	PrimaryCategoryID string   `json:"primaryCategoryId"`
	FacetValueIDs     []string `json:"facetValueIds"`
}

type EventInput struct {
	Type       string `json:"type"`
	SessionKey string `json:"sessionKey"`
}

type Ranking struct {
	Kind      string      `json:"kind"`
	Window    string      `json:"window"`
	Generated *gtime.Time `json:"generatedAt"`
	Images    []ImageCard `json:"images"`
}

type AdminOverview struct {
	PendingSubmissions      int                 `json:"pendingSubmissions" orm:"pending_submissions"`
	OpenCases               int                 `json:"openCases" orm:"open_cases"`
	PublishedImages         int                 `json:"publishedImages" orm:"published_images"`
	FailedProcessing        int                 `json:"failedProcessing" orm:"failed_processing"`
	Days                    int                 `json:"days"`
	AllTimeViews            int64               `json:"allTimeViews" orm:"all_time_views"`
	PeriodViews             int64               `json:"periodViews" orm:"period_views"`
	PreviousPeriodViews     int64               `json:"previousPeriodViews" orm:"previous_period_views"`
	PeriodFavorites         int64               `json:"periodFavorites" orm:"period_favorites"`
	PreviousPeriodFavorites int64               `json:"previousPeriodFavorites" orm:"previous_period_favorites"`
	Series                  []AdminTrafficPoint `json:"series"`
	TopImages               []AdminTrafficImage `json:"topImages"`
}

type AdminTrafficPoint struct {
	Day       string `json:"day" orm:"day"`
	Views     int64  `json:"views" orm:"views"`
	Favorites int64  `json:"favorites" orm:"favorites"`
}

type AdminTrafficImage struct {
	PublicID  string `json:"publicId" orm:"public_id"`
	ID        string `json:"id" orm:"id"`
	Title     string `json:"title" orm:"title"`
	Views     int64  `json:"views" orm:"views"`
	Favorites int64  `json:"favorites" orm:"favorites"`
}
