package model

import "github.com/yueli-official/gallery/api/internal/annotations"

type AnnotationTerm struct {
	Key        string   `json:"key"`
	Name       string   `json:"name"`
	Group      string   `json:"group"`
	Definition string   `json:"definition"`
	Aliases    []string `json:"aliases"`
	Person     bool     `json:"person"`
}

type AnnotationEditor struct {
	Version string              `json:"version"`
	Terms   []AnnotationTerm    `json:"terms"`
	Items   []annotations.State `json:"items"`
}

type AnnotationEdit struct {
	ImageID  string                `json:"imageId"`
	AssetID  string                `json:"assetId"`
	Revision int64                 `json:"revision"`
	Document *annotations.Document `json:"document"`
}

type AnnotationInput struct {
	Version string           `json:"version"`
	Items   []AnnotationEdit `json:"items"`
}
