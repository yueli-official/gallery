package gallery

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"sort"
	"strings"

	"github.com/yueli-official/gallery/api/internal/galleryerr"
	"github.com/yueli-official/gallery/api/internal/model"
)

func seededDiverse(seed string, candidates []model.ImageCard, limit int) []model.ImageCard {
	type scored struct {
		card  model.ImageCard
		score uint64
	}
	values := make([]scored, 0, len(candidates))
	for _, candidate := range candidates {
		digest := sha256.Sum256([]byte(seed + "\x00" + candidate.ID))
		values = append(values, scored{card: candidate, score: binary.BigEndian.Uint64(digest[:8])})
	}
	sort.SliceStable(values, func(i, j int) bool { return values[i].score < values[j].score })
	result := make([]model.ImageCard, 0, min(limit, len(values)))
	lastCategory := ""
	for len(values) > 0 && len(result) < limit {
		pick := 0
		if values[0].card.PrimaryCategorySlug == lastCategory {
			for index := 1; index < len(values); index++ {
				if values[index].card.PrimaryCategorySlug != lastCategory {
					pick = index
					break
				}
			}
		}
		result = append(result, values[pick].card)
		lastCategory = values[pick].card.PrimaryCategorySlug
		values = append(values[:pick], values[pick+1:]...)
	}
	return result
}

func normalizeCards(values []model.ImageCard) {
	for index := range values {
		values[index].ID = PublicID(values[index].ID)
		values[index].Metrics = model.Metrics{Views: values[index].ViewCount, Favorites: values[index].FavoriteCount}
	}
}

func normalizeTagCandidates(values []model.TagCandidate, selected string) {
	selected = strings.TrimSpace(selected)
	for index := range values {
		values[index].ID = PublicID(values[index].ID)
		values[index].Selected = values[index].Slug == selected
	}
}

func nonNilTagCandidates(values []model.TagCandidate) []model.TagCandidate {
	if values == nil {
		return []model.TagCandidate{}
	}
	return values
}

func normalizeDetail(value *model.ImageDetail) {
	if value == nil {
		return
	}
	value.ID = PublicID(value.ID)
	value.Metrics = model.Metrics{Views: value.ViewCount, Favorites: value.FavoriteCount}
	if value.Tags == nil {
		value.Tags = []string{}
	}
	if value.Facets == nil {
		value.Facets = []model.FacetValueAssignment{}
	}
	for index := range value.Facets {
		value.Facets[index].FacetID = PublicID(value.Facets[index].FacetID)
		value.Facets[index].ValueID = PublicID(value.Facets[index].ValueID)
	}
}

func normalizeCollection(value *model.Collection) {
	if value == nil {
		return
	}
	value.ID = PublicID(value.ID)
	value.CoverImageID = PublicID(value.CoverImageID)
}

func normalizeSubmission(value *model.Submission) {
	if value == nil {
		return
	}
	value.ID = PublicID(value.ID)
	value.ImageID = PublicID(value.ImageID)
}

func normalizeSubject(subject *model.Subject) error {
	if subject == nil {
		return galleryerr.Forbidden()
	}
	subject.Kind = defaultString(strings.TrimSpace(subject.Kind), "user")
	subject.ID = strings.TrimSpace(subject.ID)
	if subject.ID == "" || !oneOf(subject.Kind, "user", "guest", "operator") {
		return galleryerr.Forbidden()
	}
	return nil
}

func nonNilCards(values []model.ImageCard) []model.ImageCard {
	if values == nil {
		return []model.ImageCard{}
	}
	return values
}

func bounded(value, low, high, fallback int) int {
	if value == 0 {
		return fallback
	}
	if value < low {
		return low
	}
	if value > high {
		return high
	}
	return value
}

func defaultString(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func oneOf(value string, choices ...string) bool {
	for _, choice := range choices {
		if value == choice {
			return true
		}
	}
	return false
}

func (s *Service) String() string {
	return fmt.Sprintf("GalleryService(store=%T)", s.store)
}
