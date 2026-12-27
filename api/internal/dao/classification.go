package dao

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/lib/pq"
	"github.com/yueli-official/foundation/go/classification"
	"github.com/yueli-official/gallery/api/internal/galleryerr"
	"github.com/yueli-official/gallery/api/internal/model"
)

func (p *PG) ClassificationRevision(ctx context.Context) (uint64, error) {
	value, err := p.db.GetValue(ctx, `
SELECT revision
FROM gallery_classification_catalogs
WHERE catalog_key = 'gallery'`)
	if err != nil {
		return 0, gerror.Wrap(err, "query gallery classification revision")
	}
	if value.IsEmpty() {
		return 0, galleryerr.NotInitialized("classification_catalog")
	}
	return value.Uint64(), nil
}

func (p *PG) ClassificationSnapshot(ctx context.Context) (classification.Snapshot, error) {
	type catalogRow struct {
		ID       string `orm:"id"`
		Revision uint64 `orm:"revision"`
	}
	type policyRow struct {
		Key            string `orm:"policy_key"`
		SchemaVersion  uint16 `orm:"schema_version"`
		PolicyRevision uint64 `orm:"policy_revision"`
		Document       string `orm:"document"`
	}

	var snapshot classification.Snapshot
	err := p.db.Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		tx = tx.Ctx(ctx)
		if _, err := tx.Ctx(ctx).Exec(`SET TRANSACTION ISOLATION LEVEL REPEATABLE READ, READ ONLY`); err != nil {
			return gerror.Wrap(err, "start gallery classification snapshot")
		}

		var catalog *catalogRow
		if err := tx.Raw(`
SELECT id::text AS id, revision
FROM gallery_classification_catalogs
WHERE catalog_key = 'gallery'`).Scan(&catalog); err != nil {
			return gerror.Wrap(err, "query gallery classification catalog")
		}
		if catalog == nil {
			return galleryerr.NotInitialized("classification_catalog")
		}

		snapshot = classification.Snapshot{CatalogID: catalog.ID, Revision: catalog.Revision}
		if err := tx.Raw(`
SELECT id::text AS id, COALESCE(parent_id::text, '') AS parent_id, slug, name, status,
       editorial_position, COALESCE(replacement_id::text, '') AS replacement_id
FROM gallery_categories
WHERE catalog_id = ?::uuid
ORDER BY id`, catalog.ID).Scan(&snapshot.Categories); err != nil {
			return gerror.Wrap(err, "query gallery classification categories")
		}
		if err := tx.Raw(`
SELECT id::text AS id, slug, name, status, editorial_position,
       COALESCE(replacement_id::text, '') AS replacement_id
FROM gallery_facets
WHERE catalog_id = ?::uuid
ORDER BY id`, catalog.ID).Scan(&snapshot.Facets); err != nil {
			return gerror.Wrap(err, "query gallery classification facets")
		}
		if err := tx.Raw(`
SELECT id::text AS id, facet_id::text AS facet_id, COALESCE(parent_id::text, '') AS parent_id,
       slug, name, status, editorial_position, COALESCE(replacement_id::text, '') AS replacement_id
FROM gallery_facet_values
WHERE catalog_id = ?::uuid
ORDER BY facet_id, id`, catalog.ID).Scan(&snapshot.FacetValues); err != nil {
			return gerror.Wrap(err, "query gallery classification facet values")
		}

		var rows []policyRow
		if err := tx.Raw(`
SELECT policy_key, schema_version, policy_revision, document::text AS document
FROM gallery_classification_policy_profiles
WHERE catalog_id = ?::uuid
ORDER BY policy_key`, catalog.ID).Scan(&rows); err != nil {
			return gerror.Wrap(err, "query gallery classification policies")
		}
		for _, row := range rows {
			policy := classification.PolicyProfile{
				Key:            row.Key,
				SchemaVersion:  row.SchemaVersion,
				PolicyRevision: row.PolicyRevision,
			}
			decoder := json.NewDecoder(strings.NewReader(row.Document))
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(&policy); err != nil {
				return gerror.Wrapf(err, "decode gallery classification policy %q", row.Key)
			}
			if err := ensureJSONDocumentEnd(decoder); err != nil {
				return gerror.Wrapf(err, "decode gallery classification policy %q", row.Key)
			}
			snapshot.Policies = append(snapshot.Policies, policy)
		}
		return nil
	})
	if err != nil {
		return classification.Snapshot{}, err
	}
	return snapshot, nil
}

func (p *PG) ClassificationTagMatches(ctx context.Context, lookups []classification.TagLookupRequest) ([]classification.TagMatch, string, error) {
	if len(lookups) == 0 {
		return []classification.TagMatch{}, "", nil
	}
	keys := make([]string, 0, len(lookups))
	for _, lookup := range lookups {
		keys = append(keys, lookup.LookupKey)
	}
	keyArray, err := pq.StringArray(keys).Value()
	if err != nil {
		return nil, "", gerror.Wrap(err, "encode gallery classification tag lookup keys")
	}
	type matchRow struct {
		LookupKey      string `orm:"lookup_key"`
		Kind           string `orm:"kind"`
		TagID          string `orm:"tag_id"`
		FreshnessToken string `orm:"freshness_token"`
	}
	var rows []matchRow
	if err := p.db.Ctx(ctx).Raw(`
WITH requested AS (
    SELECT lookup_key, ordinal
    FROM unnest(?::text[]) WITH ORDINALITY AS input(lookup_key, ordinal)
), catalog AS (
    SELECT id
    FROM gallery_classification_catalogs
    WHERE catalog_key = 'gallery'
)
SELECT requested.lookup_key,
	   CASE
	       WHEN entry.lookup_key IS NULL THEN 'not_found'
	       WHEN target.status = 'active' THEN entry.kind
	       ELSE 'inactive'
	   END AS kind,
	   COALESCE(target.id::text, '') AS tag_id,
       pg_current_snapshot()::text AS freshness_token
FROM requested
CROSS JOIN catalog
LEFT JOIN gallery_tag_lookup_entries entry
  ON entry.catalog_id = catalog.id AND entry.lookup_key = requested.lookup_key
LEFT JOIN gallery_tags target ON target.id = entry.target_tag_id
ORDER BY requested.ordinal`, keyArray).Scan(&rows); err != nil {
		return nil, "", gerror.Wrap(err, "query gallery classification tag matches")
	}
	if len(rows) != len(keys) {
		return nil, "", galleryerr.NotInitialized("classification_catalog")
	}
	matches := make([]classification.TagMatch, 0, len(rows))
	freshnessToken := ""
	for _, row := range rows {
		matches = append(matches, classification.TagMatch{
			LookupKey: row.LookupKey,
			Kind:      classification.TagMatchKind(row.Kind),
			TagID:     row.TagID,
		})
		freshnessToken = row.FreshnessToken
	}
	return matches, freshnessToken, nil
}

func ensureJSONDocumentEnd(decoder *json.Decoder) error {
	var trailing any
	err := decoder.Decode(&trailing)
	if errors.Is(err, io.EOF) {
		return nil
	}
	if err == nil {
		return errors.New("unexpected trailing JSON value")
	}
	return err
}

func (p *PG) ClassificationCandidateCounts(ctx context.Context, input model.ImageQuery, requests []classification.CandidateCountGroupRequest) ([]classification.CandidateCountGroup, string, error) {
	if len(requests) == 0 {
		return []classification.CandidateCountGroup{}, "", nil
	}
	type candidatePayload struct {
		Section     string   `json:"section"`
		ValueID     string   `json:"value_id"`
		MatchingIDs []string `json:"matching_ids"`
	}
	type countRow struct {
		ValueID string `orm:"value_id"`
		Count   int64  `orm:"object_count"`
	}
	groups := make([]classification.CandidateCountGroup, 0, len(requests))
	freshnessToken := ""
	err := p.db.Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		tx = tx.Ctx(ctx)
		if _, err := tx.Ctx(ctx).Exec(`SET TRANSACTION ISOLATION LEVEL REPEATABLE READ, READ ONLY`); err != nil {
			return gerror.Wrap(err, "start gallery candidate count snapshot")
		}
		for _, request := range requests {
			payload := make([]candidatePayload, 0, len(request.Candidates))
			for _, candidate := range request.Candidates {
				payload = append(payload, candidatePayload{Section: input.FacetSections[candidate.ValueID], ValueID: candidate.ValueID, MatchingIDs: candidate.MatchingIDs})
			}
			encoded, err := json.Marshal(payload)
			if err != nil {
				return gerror.Wrap(err, "encode gallery candidate count buckets")
			}
			countInput := input
			if request.Kind == classification.FilterGroupFacet {
				countInput.OmitFacetOwner = request.OwnerID
			}
			where, args := publicImagePredicates(countInput, request.OtherFilters)
			var assignments string
			switch request.Kind {
			case classification.FilterGroupCategory:
				assignments = "SELECT category_id AS value_id,image_id FROM gallery_image_category_assignments"
			case classification.FilterGroupFacet:
				assignments = "SELECT facet_value_id AS value_id,image_id FROM gallery_image_facet_assignments"
			default:
				return fmt.Errorf("unsupported gallery candidate group %q", request.Kind)
			}
			// Evaluate eligibility and full-text/annotation filters once per owner.
			// Only the other sections of this same facet depend on the candidate.
			sectionFilters := ""
			for _, group := range input.RequiredFacetGroups {
				if request.Kind != classification.FilterGroupFacet || group.OwnerID != request.OwnerID || group.KeepForCounts {
					continue
				}
				sectionFilters += ` AND (c.section=? OR EXISTS (SELECT 1 FROM gallery_image_facet_assignments required_assignment
				   WHERE required_assignment.image_id=a.image_id AND required_assignment.facet_value_id=ANY(?::uuid[])))`
				args = append(args, group.Section, uuidArrayLiteral(group.ValueIDs))
			}
			query := `
WITH candidates AS (
    SELECT section, value_id::uuid AS value_id, matching_ids
    FROM jsonb_to_recordset(?::jsonb) AS candidate(section text, value_id text, matching_ids jsonb)
), eligible AS MATERIALIZED (
    SELECT i.id FROM gallery_images i WHERE ` + strings.Join(where, " AND ") + `
)
SELECT c.value_id::text AS value_id, COUNT(DISTINCT e.id)::bigint AS object_count
FROM candidates c
LEFT JOIN LATERAL jsonb_array_elements_text(c.matching_ids) m(id) ON TRUE
LEFT JOIN (` + assignments + `) a ON a.value_id=m.id::uuid
LEFT JOIN eligible e ON e.id=a.image_id` + sectionFilters + `
GROUP BY c.value_id
ORDER BY c.value_id`
			queryArgs := append([]any{string(encoded)}, args...)
			var rows []countRow
			if err := tx.Raw(query, queryArgs...).Scan(&rows); err != nil {
				return gerror.Wrap(err, "query gallery contextual candidate counts")
			}
			group := classification.CandidateCountGroup{Kind: request.Kind, OwnerID: request.OwnerID}
			for _, row := range rows {
				group.Counts = append(group.Counts, classification.CandidateCount{ValueID: row.ValueID, Count: row.Count})
			}
			groups = append(groups, group)
		}
		value, err := tx.GetValue(`SELECT pg_current_snapshot()::text`)
		if err != nil {
			return gerror.Wrap(err, "read gallery candidate count snapshot")
		}
		freshnessToken = value.String()
		return nil
	})
	if err != nil {
		return nil, "", err
	}
	return groups, freshnessToken, nil
}

func (p *PG) PublicTagCandidates(ctx context.Context, input model.ImageQuery, plan classification.FilterPlan, limit int) ([]model.TagCandidate, error) {
	input.Tag = ""
	where, args := publicImagePredicates(input, plan)
	query := `
SELECT tag.id::text AS id,
       tag.current_slug AS slug,
       tag.current_name AS name,
       COUNT(DISTINCT i.id)::bigint AS count
FROM gallery_images i
JOIN gallery_image_tag_assignments assignment ON assignment.image_id = i.id
JOIN gallery_tags tag ON tag.id = assignment.tag_id
WHERE ` + strings.Join(where, " AND ") + `
  AND tag.status = 'active'
GROUP BY tag.id, tag.current_slug, tag.current_name
HAVING COUNT(DISTINCT i.id) > 0
ORDER BY count DESC, LOWER(tag.current_name), tag.id
LIMIT ?`
	args = append(args, boundedTagCandidateLimit(limit))
	var values []model.TagCandidate
	if err := p.db.Ctx(ctx).Raw(query, args...).Scan(&values); err != nil {
		return nil, gerror.Wrap(err, "query gallery public tag candidates")
	}
	if values == nil {
		values = []model.TagCandidate{}
	}
	return values, nil
}

func boundedTagCandidateLimit(limit int) int {
	if limit < 1 {
		return 24
	}
	if limit > 60 {
		return 60
	}
	return limit
}
