package model

type SidebarAppearance struct {
	Delivery *MediaDelivery `json:"delivery,omitempty" orm:"-"`
	Mode     string         `json:"mode" orm:"sidebar_mode"`
	ImageID  string         `json:"imageId" orm:"sidebar_image_id"`
	AssetID  string         `json:"assetId" orm:"asset_id"`
	Overlay  float64        `json:"overlay" orm:"sidebar_overlay"`
}

type ClassificationPresentation struct {
	Delivery *MediaDelivery `json:"delivery,omitempty" orm:"-"`
	Kind     string         `json:"kind" orm:"kind"`
	NodeID   string         `json:"nodeId" orm:"node_id"`
	Mode     string         `json:"mode" orm:"mode"`
	Icon     string         `json:"icon" orm:"icon"`
	ImageID  string         `json:"imageId" orm:"image_id"`
	AssetID  string         `json:"assetId" orm:"asset_id"`
}

// MediaDelivery is transient authorization, not persisted presentation data.
type MediaDelivery struct {
	Mode       string            `json:"mode"`
	ExpiresAt  string            `json:"expiresAt"`
	Renditions map[string]string `json:"renditions"`
}

type GalleryAppearance struct {
	Sidebar        SidebarAppearance            `json:"sidebar"`
	Classification []ClassificationPresentation `json:"classification"`
}

type SavedFilterQuery struct {
	Grouped     bool   `json:"grouped,omitempty"`
	Features    string `json:"features,omitempty"`
	Exclude     string `json:"exclude,omitempty"`
	SamePerson  bool   `json:"samePerson,omitempty"`
	Search      string `json:"q"`
	Categories  string `json:"categories"`
	Facets      string `json:"facets"`
	Tag         string `json:"tag"`
	MatchAll    bool   `json:"matchAll"`
	Orientation string `json:"orientation"`
	MinLongEdge int    `json:"minLongEdge"`
}

type SavedFilter struct {
	ID    string           `json:"id" orm:"id"`
	Name  string           `json:"name" orm:"name"`
	Query SavedFilterQuery `json:"query" orm:"-"`
}

type SavedFilterInput struct {
	Name  string           `json:"name"`
	Query SavedFilterQuery `json:"query"`
}

type ImageDownload struct {
	URL       string `json:"url"`
	Mime      string `json:"mime"`
	SizeBytes int64  `json:"sizeBytes"`
}
