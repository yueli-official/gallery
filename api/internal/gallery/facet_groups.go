package gallery

import (
	"github.com/yueli-official/foundation/go/classification"
	"github.com/yueli-official/gallery/api/internal/galleryerr"
	"github.com/yueli-official/gallery/api/internal/model"
)

// The catalog resolves identities, descendants and availability once. Grouping
// changes how those same buckets are combined, never who may see their images.
func compileFacetGroups(catalog *classification.Catalog, request classification.DiscoverRequest, counts []classification.CandidateCountGroupRequest, query *model.ImageQuery) error {
	if len(request.Facets) == 0 {
		return nil
	}
	request.CandidateProjection = classification.CandidateProjectionActive
	preparation := catalog.Discover(request)
	facts := preparation.FactRequest()
	active := preparation.Complete(classification.DiscoverFacts{CatalogRevision: facts.CatalogRevision, RequestToken: facts.RequestToken})
	if active.Outcome == classification.OutcomeRejected {
		return classificationValidation(active.Diagnostics)
	}
	if active.Outcome != classification.OutcomeAccepted {
		return nil
	}
	buckets := make(map[string][]string)
	for _, group := range counts {
		if group.Kind != classification.FilterGroupFacet {
			continue
		}
		for _, item := range group.Candidates {
			buckets[item.ValueID] = item.MatchingIDs
		}
	}
	query.FacetSections = make(map[string]string)
	for _, facet := range active.Candidates.Facets {
		features := facet.Slug == imageFeaturesSlug
		split := query.Grouped && facet.Slug == "work"
		if !split && !features && !query.MatchAll {
			continue
		}
		bySection := make(map[string]int)
		for _, node := range facet.Values {
			section := ""
			if split {
				section = "game"
				if node.ParentID != "" {
					section = "character"
				}
				query.FacetSections[node.ID] = section
			}
			if !node.Selected {
				continue
			}
			if len(buckets[node.ID]) == 0 {
				return galleryerr.Validation("facets", "unavailable facet value")
			}
			// Direct image-features facet references keep their intersection
			// semantics. The features query has its own groups and aliases.
			intersect := query.MatchAll || features
			index, found := bySection[section]
			if !found || intersect {
				index = len(query.RequiredFacetGroups)
				bySection[section] = index
				query.RequiredFacetGroups = append(query.RequiredFacetGroups, model.ImageFacetMatchGroup{
					OwnerID: facet.ID, Section: section, KeepForCounts: intersect,
				})
			}
			group := &query.RequiredFacetGroups[index]
			group.ValueIDs = append(group.ValueIDs, buckets[node.ID]...)
		}
	}
	return nil
}
