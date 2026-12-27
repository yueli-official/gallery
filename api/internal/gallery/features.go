package gallery

import (
	"context"

	"github.com/yueli-official/gallery/api/internal/galleryerr"
	"github.com/yueli-official/gallery/api/internal/model"
)

func (s *Service) compileFeatures(ctx context.Context, query *model.ImageQuery) error {
	if len(query.Include)+len(query.Exclude) == 0 {
		return nil
	}
	if len(query.Include)+len(query.Exclude) > 64 {
		return galleryerr.Validation("features", "too many feature filters")
	}
	terms, err := s.store.FeatureTerms(ctx)
	if err != nil {
		return err
	}
	return groupFeatures(query, terms)
}

func groupFeatures(query *model.ImageQuery, terms []model.FeatureTerm) error {
	byKey := make(map[string]model.FeatureTerm, len(terms))
	for _, term := range terms {
		byKey[term.Key] = term
	}
	seen := make(map[string]bool)
	for _, key := range query.Exclude {
		if _, ok := byKey[key]; !ok || seen[key] {
			return galleryerr.Validation("exclude", "invalid excluded feature")
		}
		seen[key] = true
	}
	sections := make(map[string]int)
	for _, key := range query.Include {
		term, ok := byKey[key]
		if !ok || seen[key] {
			return galleryerr.Validation("features", "invalid feature")
		}
		seen[key] = true
		index, found := sections[term.Group]
		if !found || query.MatchAll {
			index = len(query.Groups)
			query.Groups = append(query.Groups, model.FeatureGroup{Name: term.Group})
			sections[term.Group] = index
		}
		group := &query.Groups[index]
		if query.SamePerson && term.Person {
			group.PersonKeys = append(group.PersonKeys, key)
		} else {
			group.ImageKeys = append(group.ImageKeys, key)
		}
	}
	return nil
}
