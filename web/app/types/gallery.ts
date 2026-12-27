export interface GallerySite {
  appearance: import("./presentation").GalleryAppearance;
  name: string;
  title: string;
  description: string;
  searchPlaceholder: string;
  footerTagline: string;
  randomBatchSize: number;
  randomCandidateSize: number;
  homeSections: GalleryHomeSection[];
  submissionPolicy: GallerySubmissionPolicy;
}

export interface GallerySubmissionPolicy {
  mode: "guest" | "user" | "admin";
  guestDailyLimit: number;
  userDailyLimit: number;
  adminDailyLimit: number;
}

export type GalleryHomeSectionKey =
  "random" | "latest" | "trending";

export interface GalleryHomeSection {
  key: GalleryHomeSectionKey;
  enabled: boolean;
  position: number;
  title: string;
  actionLabel: string;
  itemLimit: number;
}

export interface GalleryMetrics {
  views: number;
  favorites: number;
}

export interface GalleryImageCard {
  publicId: string;
	 delivery?: GalleryMediaDelivery;
  id: string;
  assetId: string;
  title: string;
  altText: string;
  width: number;
  height: number;
  dominantColor: string;
  primaryCategory: string;
  primaryCategorySlug: string;
  publishedAt?: string;
  updatedAt?: string;
  metrics: GalleryMetrics;
}

export interface GalleryMediaDelivery {
  mode: "signed";
  expiresAt: string;
  renditions: Record<string, string>;
}

export interface GalleryFacetAssignment {
  facetId: string;
  valueId: string;
}

export interface GalleryFeatureOption {
  key: string;
  name: string;
  group: string;
  tier: number;
  aliases?: string[];
  person?: boolean;
  count: number;
}

export interface GalleryFeatureSubject {
  slot: number;
  position: string;
  terms: { key: string; name: string; inferred?: boolean }[];
}

export interface GalleryImage extends GalleryImageCard {
  annotations: GalleryFeatureSubject[];
  description: string;
  sourceUrl: string;
  focusX: number;
  focusY: number;
  tags: string[];
  facets: GalleryFacetAssignment[];
  favorited: boolean;
}

export interface GalleryImageMetadataCorrection {
  expectedImageUpdatedAt: string;
  title?: string;
  description?: string;
  altText?: string;
  sourceUrl?: string;
  classification?: { primaryCategoryId: string; facetValueIds: string[] };
}

export interface GalleryRelatedImageReason {
  kind: "primary_category" | "facet" | "tag";
  label: string;
}

export interface GalleryRelatedImage extends GalleryImageCard {
  reasons: GalleryRelatedImageReason[];
}

export interface GallerySpotlightCharacter {
  id: string;
  position: number;
  name: string;
  series: string;
  faction: string;
  imageUrl: string;
  thumbUrl: string;
  accent: string;
  wash: string;
  enabled?: boolean;
}

export interface GalleryCategoryCover {
  categorySlug: string;
  categoryName: string;
  imageUrl: string;
  thumbUrl: string;
  accent: string;
}

export interface GalleryHomePresentation {
  spotlight: GallerySpotlightCharacter[];
  categories: GalleryCategoryCover[];
}

export interface GalleryDiscovery {
  site: GallerySite;
  seed: string;
  images: GalleryImageCard[];
  categories: GalleryClassificationNode[];
  facets: GalleryFacet[];
  tags: GalleryTagCandidate[];
  spotlight: GallerySpotlightCharacter[];
}

export interface GallerySubmissionOptions {
  categories: GalleryClassificationNode[];
  facets: GalleryFacet[];
  guestSubmissionsEnabled: boolean;
  memberSubmissionsEnabled: boolean;
  guestSubmissionHourlyLimit: number;
  guestSubmissionDailyLimit: number;
  memberSubmissionDailyLimit: number;
  adminSubmissionDailyLimit: number;
}

export interface GalleryClassificationNode {
  id: string;
  parentId?: string;
  slug: string;
  name: string;
  count: number;
  selected: boolean;
  coverUrl?: string;
  coverThumbUrl?: string;
  coverAccent?: string;
}

export interface GalleryTagCandidate {
  id: string;
  slug: string;
  name: string;
  count: number;
  selected: boolean;
}

export interface GalleryFacet {
  minValues: number;
  maxValues: number;
  id: string;
  slug: string;
  name: string;
  values: GalleryClassificationNode[];
}

export interface GalleryImagePage {
  features: GalleryFeatureOption[];
  items: GalleryImageCard[];
  page: number;
  size: number;
  total: number;

  diagnostics: GalleryClassificationDiagnostic[];
  categories: GalleryClassificationNode[];
  facets: GalleryFacet[];
  tags: GalleryTagCandidate[];
}

export interface GalleryAdminImage extends GalleryImageCard {
  annotationStatus: import("../utils/annotation-editor").AnnotationStatus;
  primaryCategoryId: string;
  description: string;
  sourceUrl: string;
  processingState: "queued" | "processing" | "ready" | "failed";
  reviewState: "not_required" | "pending" | "approved" | "rejected";
  publicationState: "draft" | "published" | "hidden" | "deleted";
  safetyState: "pending" | "safe" | "uncertain" | "blocked" | "unavailable";
  publicRenditionReady: boolean;
  facets: GalleryFacetAssignment[];
  tags: Array<{ id: string; name: string }>;
  createdAt?: string;
}

export interface GalleryAdminImagePage {
  items: GalleryAdminImage[];
  page: number;
  size: number;
  total: number;

  counts: Record<string, number>;
}

export interface GallerySearchSuggestion {
  key: string;
  label: string;
  context: string;
}

export interface GalleryClassificationDiagnostic {
  code: string;
  path: string[];
  reference?: string;
  params?: Record<string, string>;
}

export type GalleryClassificationStatus =
  "draft" | "active" | "inactive" | "replaced";

export interface GalleryClassificationCatalogNode {
  visual?: import("./presentation").GalleryPresentationRule;
  id: string;
  parentId: string;
  slug: string;
  name: string;
  status: GalleryClassificationStatus;
  editorialPosition?: number;
  replacementId: string;
}

export interface GalleryClassificationCatalogFacet {
  visual?: import("./presentation").GalleryPresentationRule;
  id: string;
  slug: string;
  name: string;
  status: GalleryClassificationStatus;
  editorialPosition?: number;
  replacementId: string;
  values: GalleryClassificationCatalogNode[];
}

export interface GalleryClassificationCatalog {
  revision: number;
  categories: GalleryClassificationCatalogNode[];
  facets: GalleryClassificationCatalogFacet[];
}

export interface GalleryClassificationChildMove {
  childId: string;
  parentId: string;
}

export interface GalleryClassificationGovernanceCommand {
  operation: "set_status" | "reparent" | "merge" | "delete";
  kind: "category" | "facet" | "facet_value" | "tag";
  id: string;
  targetId?: string;
  parentId?: string;
  status?: GalleryClassificationStatus;
  childPlan: GalleryClassificationChildMove[];
  deleteAllRelated: boolean;
}

export interface GalleryClassificationGovernanceStep {
  kind: string;
  identityKind: string;
  sourceId: string;
  targetId: string;
  parentId: string;
  status: string;
  affectedCount: number;
}

export interface GalleryClassificationGovernancePreview {
  catalogRevision: number;
  outcome: "planned" | "rejected";
  diagnostics: GalleryClassificationDiagnostic[];
  plan: {
    expectedCatalogRevision: number;
    expectedRequestToken: string;
    expectedImpactToken: string;
    steps: GalleryClassificationGovernanceStep[];
  };
}

export interface GalleryClassificationTag {
  visual?: import("./presentation").GalleryPresentationRule;
  id: string;
  name: string;
  slug: string;
  status: GalleryClassificationStatus;
  replacementId: string;
  assignmentCount: number;
  aliasCount: number;
}

export interface GalleryClassificationTagPage {
  items: GalleryClassificationTag[];
  nextCursor?: string;
}

export interface GalleryClassificationTagProposal {
  id: string;
  submissionId: string;
  imagePublicId: string;
  imageId: string;
  imageTitle: string;
  proposerId: string;
  proposerKind: "user" | "guest";
  inputValue: string;
  lookupKey: string;
  status: "pending" | "approved" | "rejected";
  resolvedTagId: string;
  createdAt?: string;
  reviewedAt?: string;
}

export interface GalleryFavorites {
  id: string;
  kind: "gallery.favorites";
  resourceKind: "gallery.image";
  ownerKind: "user";
  visibility: "private";
  name: string;
  description: string;
  version: number;
  itemCount: number;
  createdAt?: string;
  updatedAt?: string;
  items: GalleryImageCard[];
  page: number;
  size: number;

  total: number;
}

export interface GallerySubmission {
  id: string;
  assetId: string;
  imagePublicId: string;
  imageId: string;
  title: string;
  description: string;
  sourceUrl: string;
  altText: string;
  primaryCategoryId: string;
  processingState: "queued" | "processing" | "ready" | "failed";
  reviewState: "not_required" | "pending" | "approved" | "rejected";
  safetyState: "pending" | "safe" | "uncertain" | "blocked" | "unavailable";
  outcome:
    "pending" | "published" | "duplicate" | "rejected" | "withdrawn" | "failed";
  failureCode: string;
  reviewNote: string;
  createdAt?: string;
  updatedAt?: string;
}

export interface GalleryAdminSubmissionPage {
  items: GallerySubmission[];
  page: number;
  size: number;
  total: number;

}

export interface GalleryRanking {
  kind: "trending" | "most_viewed" | "most_favorited";
  window: "24h" | "7d" | "30d" | "all";
  generatedAt?: string;
  images: GalleryImageCard[];
}

export interface GalleryCase {
  proposedMetadata?: GalleryImageMetadataCorrection;
  id: string;
  imagePublicId: string;
  imageId: string;
  submissionId: string;
  kind:
    | "report"
    | "source_correction"
    | "metadata_correction"
    | "safety_uncertain"
    | "near_duplicate"
    | "takedown";
  status: "open" | "reviewing" | "resolved" | "dismissed";
  reason: string;
  description: string;
  proposedSourceUrl: string;
  resolutionNote: string;
  createdAt?: string;
  updatedAt?: string;
}

export interface GalleryAdminCasePage {
  items: GalleryCase[];
  page: number;
  size: number;
  total: number;

}

export interface GalleryAdminOverview {
  pendingSubmissions: number;
  openCases: number;
  publishedImages: number;
  failedProcessing: number;
  days: number;
  allTimeViews: number;
  periodViews: number;
  previousPeriodViews: number;
  periodFavorites: number;
  previousPeriodFavorites: number;
  series: GalleryAdminTrafficPoint[];
  topImages: GalleryAdminTrafficImage[];
}

export type GalleryCommentStatus = "pending" | "approved" | "spam" | "trash";

export interface GalleryComment {
  likes: number;
  liked: boolean;
  own: boolean;
  reported: boolean;
  id: string;
  parentId?: string;
  authorName: string;
  avatarUrl?: string;
  isAnonymous: boolean;
  content: string;
  createdAt: string;
  replies?: GalleryComment[];
}

export interface GalleryCommentPage {
  closed: boolean;
  anonymous: boolean;
  items: GalleryComment[];
  total: number;
  page: number;
  size: number;
}

export interface GalleryAdminComment {
  imageAssetId?: string;
  id: string;
  imagePublicId: string;
  imageId: string;
  imageTitle: string;
  parentId?: string;
  parentAuthorName?: string;
  parentContent?: string;
  authorName: string;
  avatarUrl?: string;
  authorEmail?: string;
  userKey?: string;
  content: string;
  status: GalleryCommentStatus;
  ip?: string;
  createdAt: string;
}

export interface GalleryAdminCommentPage {
  items: GalleryAdminComment[];
  total: number;
  page: number;
  size: number;
}

export interface GalleryAdminTrafficPoint {
  day: string;
  views: number;
  favorites: number;
}

export interface GalleryAdminTrafficImage {
  publicId: string;
  id: string;
  title: string;
  views: number;
  favorites: number;
}

export interface GalleryUploadedAsset {
  id: string;
  filename: string;
  mime: string;
  size: number;
  width?: number;
  height?: number;
}
