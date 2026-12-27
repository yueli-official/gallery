package model

type FeatureFilter struct {
	Include, Exclude []string
	SamePerson       bool
	Groups           []FeatureGroup
}

type FeatureGroup struct {
	Name                  string
	ImageKeys, PersonKeys []string
}

type FeatureTerm struct {
	Key     string   `json:"key"`
	Name    string   `json:"name"`
	Group   string   `json:"group" orm:"display_group"`
	Tier    int      `json:"tier"`
	Person  bool     `json:"person,omitempty"`
	Aliases []string `json:"aliases,omitempty" orm:"-"`
}

type FeatureOption struct {
	FeatureTerm
	Count int `json:"count"`
}

type FeatureSubject struct {
	Slot     int            `json:"slot"`
	Position string         `json:"position"`
	Terms    []FeatureLabel `json:"terms"`
}

type FeatureLabel struct {
	Key      string `json:"key"`
	Name     string `json:"name"`
	Inferred bool   `json:"inferred,omitempty"`
}
