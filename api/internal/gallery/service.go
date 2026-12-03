package gallery

import (
	"context"
	"sync"
	"time"

	"github.com/yueli-official/foundation/go/abuse"
	"github.com/yueli-official/foundation/go/classification"
	"github.com/yueli-official/gallery/api/internal/assetreferences"
	"github.com/yueli-official/gallery/api/internal/collection"
	"github.com/yueli-official/gallery/api/internal/galleryabuse"
	"github.com/yueli-official/gallery/api/internal/model"
)

type Store interface {
	SubmissionPolicy(context.Context) (model.SubmissionPolicy, error)
	SavedFilters(context.Context, string) ([]model.SavedFilter, error)
	SaveFilter(context.Context, string, model.SavedFilterInput) (*model.SavedFilter, error)
	DeleteSavedFilter(context.Context, string, string) error
	SiteSettings(context.Context) (*model.SiteSettings, error)
	UpdateSiteSettings(context.Context, model.SiteSettingsUpdateInput) (*model.SiteSettings, error)
	ClassificationRevision(context.Context) (uint64, error)
	ClassificationSnapshot(context.Context) (classification.Snapshot, error)
	ClassificationTagMatches(context.Context, []classification.TagLookupRequest) ([]classification.TagMatch, string, error)
	ClassificationCandidateCounts(context.Context, model.ImageQuery, []classification.CandidateCountGroupRequest) ([]classification.CandidateCountGroup, string, error)
	PublicTagCandidates(context.Context, model.ImageQuery, classification.FilterPlan, int) ([]model.TagCandidate, error)
	ClassificationGovernanceImpacts(context.Context, []classification.ImpactRequest) ([]classification.ReferenceImpact, string, error)
	ExecuteClassificationGovernance(context.Context, string, classification.GovernFactRequest, classification.GovernancePlan) (uint64, error)
	ClassificationTags(context.Context, model.ClassificationTagCursor, int) ([]model.ClassificationTag, bool, error)
	TagSuggestions(context.Context, string, int) ([]model.TagCandidate, error)
	ProposeImageTags(context.Context, model.Subject, string, []classification.TagLookupRequest) ([]model.ClassificationTagProposal, error)
	ClassificationTagProposals(context.Context, string, int, int) ([]model.ClassificationTagProposal, int, error)
	ReviewClassificationTagProposal(context.Context, string, string, model.ClassificationTagProposalReviewInput) (*model.ClassificationTagProposal, bool, error)
	RandomCandidates(context.Context, int) ([]model.ImageCard, error)
	ListImages(context.Context, model.ImageQuery, classification.FilterPlan) ([]model.ImageCard, int, error)
	Image(context.Context, string, string) (*model.ImageDetail, error)
	RelatedImages(context.Context, string, int) ([]model.RelatedImage, error)
	HasTombstone(context.Context, string) (bool, error)
	PublicCollections(context.Context) ([]model.Collection, error)
	EditorialCollections(context.Context) ([]model.Collection, error)
	PublicCollection(context.Context, string, int, int) (*model.CollectionDetail, error)
	CreateEditorialCollection(context.Context, string, model.EditorialCollectionInput) (*model.Collection, error)
	UpdateEditorialCollection(context.Context, string, model.EditorialCollectionUpdateInput) (*model.Collection, error)
	ReorderEditorialMembers(context.Context, string, int64, []string) (*model.Collection, error)
	Ranking(context.Context, string, string, int) (*model.Ranking, error)
	CreateSubmission(context.Context, model.Subject, model.SubmissionInput, string, int) (*model.Submission, error)
	MySubmissions(context.Context, model.Subject, model.MySubmissionQuery) ([]model.Submission, int, error)
	WithdrawSubmission(context.Context, model.Subject, string) (*model.Submission, error)
	FailSubmission(context.Context, string, string) error
	CollectionDetail(context.Context, string, int, int) (*model.CollectionDetail, error)
	FavoritesDetail(context.Context, string, int, int, string) (*model.CollectionDetail, error)
	CreateCase(context.Context, model.Subject, string, model.CaseInput) (*model.Case, error)
	Case(context.Context, string) (*model.Case, error)
	AdminOverview(context.Context, int) (*model.AdminOverview, error)
	AdminImages(context.Context, model.AdminImageQuery) ([]model.AdminImage, int, error)
	AdminImage(context.Context, string) (*model.AdminImage, error)
	AdminImageCounts(context.Context) (map[string]int, error)
	UpdateAdminImage(context.Context, string, model.AdminImageUpdateInput) (*model.AdminImage, error)
	DeleteAdminImage(context.Context, string, string, string) error
	SetImagePrimaryCategory(context.Context, string, string) error
	ReviewQueue(context.Context, model.AdminSubmissionQuery) ([]model.Submission, int, error)
	ReviewSubmission(context.Context, string, string, model.SubmissionReviewInput) (*model.Submission, error)
	MarkImagePublicRenditionReady(context.Context, string) error
	HideImage(context.Context, string, string, string) error
	Cases(context.Context, model.AdminCaseQuery) ([]model.Case, int, error)
	ResolveCase(context.Context, string, string, model.CaseResolutionInput) (*model.Case, error)
	RecordEvent(context.Context, model.Subject, string, model.EventInput) error
}

type ClassificationCreationStore interface {
	CreateClassificationIdentity(context.Context, string, model.ClassificationIdentityCreateInput) (*model.ClassificationIdentityCreateResult, error)
}

type DiscoveryPresentationStore interface {
	SpotlightCharacters(context.Context) ([]model.SpotlightCharacter, error)
	CategoryCovers(context.Context) (map[string]model.CategoryCover, error)
}

type HomePresentationStore interface {
	HomePresentation(context.Context) (*model.HomePresentation, error)
	ReplaceHomePresentation(context.Context, model.HomePresentationUpdateInput) error
}

type ClassificationUpdateStore interface {
	UpdateClassificationIdentity(context.Context, string, string, model.ClassificationIdentityUpdateInput) (*model.ClassificationIdentityCreateResult, error)
}

type Service struct {
	store            Store
	collections      *collection.Service
	assets           AssetReferencePort
	media            MediaAuthorizationPort
	clock            func() time.Time
	catalogMu        sync.Mutex
	catalog          *classification.Catalog
	catalogRevision  uint64
	catalogCheckedAt time.Time
	abuse            galleryabuse.Actions
}

type AssetReferencePort interface {
	SignOriginal(context.Context, string) (*model.ImageDownload, error)
	RegisterSubmission(context.Context, string, string, string, string) error
	UnregisterSubmission(context.Context, string, string, string) error
	PrepareSubmission(context.Context, string) (model.SubmissionAssetFacts, error)
	PublishImage(context.Context, string, string, string, string) error
	UnpublishImage(context.Context, string, string) error
}

type SubmissionProcessingStore interface {
	ClaimSubmissionProcessing(context.Context, int) ([]model.Submission, error)
	CompleteSubmissionProcessing(context.Context, string, model.SubmissionAssetFacts) error
	SubmissionAssetID(context.Context, string) (string, error)
}

type PublicationReconciliationStore interface {
	PublishedImageCandidates(context.Context, string, int) ([]model.ImagePublicationCandidate, error)
	SynchronizeImagePublication(context.Context, model.ImagePublicationCandidate, assetreferences.PublicationPort) error
}

type GuestClaimStore interface {
	ClaimGuestSubmissions(context.Context, string, string) (int64, error)
}

func New(store Store) *Service {
	service := &Service{store: store, clock: time.Now}
	collectionStore, storeOK := any(store).(collection.Store)
	resources, resourceOK := any(store).(collection.ResourcePort)
	if storeOK && resourceOK {
		service.collections, _ = collection.New(collectionStore, resources, collection.GalleryKinds()...)
	}
	return service
}

func (s *Service) SetAssetReferencePort(port AssetReferencePort) { s.assets = port }

func (s *Service) SetAbuse(module abuse.Module) error {
	actions, err := galleryabuse.Bind(module)
	if err != nil {
		return err
	}
	s.abuse = actions
	return nil
}
