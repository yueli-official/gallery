package dao

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/lib/pq"

	"github.com/yueli-official/foundation/go/classification"
	"github.com/yueli-official/gallery/api/internal/galleryerr"
)

type governanceRaw func(string, ...any) *gdb.Model

type governanceImpactRow struct {
	ID               string         `orm:"id"`
	Exists           bool           `orm:"exists"`
	Status           string         `orm:"status"`
	DirectChildIDs   pq.StringArray `orm:"direct_child_ids"`
	AssignmentCount  int64          `orm:"assignment_count"`
	PrimaryCount     int64          `orm:"primary_count"`
	AliasCount       int64          `orm:"alias_count"`
	ReplacementCount int64          `orm:"replacement_count"`
	HistoricalCount  int64          `orm:"historical_count"`
}

func (p *PG) ClassificationGovernanceImpacts(ctx context.Context, requests []classification.ImpactRequest) ([]classification.ReferenceImpact, string, error) {
	if len(requests) == 0 {
		return []classification.ReferenceImpact{}, "", nil
	}
	var impacts []classification.ReferenceImpact
	err := p.db.Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		tx = tx.Ctx(ctx)
		if _, err := tx.Ctx(ctx).Exec(`SET TRANSACTION ISOLATION LEVEL REPEATABLE READ, READ ONLY`); err != nil {
			return gerror.Wrap(err, "start gallery governance impact snapshot")
		}
		var err error
		impacts, err = loadClassificationGovernanceImpacts(tx.Raw, requests)
		return err
	})
	if err != nil {
		return nil, "", err
	}
	return impacts, classificationGovernanceImpactToken(requests, impacts), nil
}

func loadClassificationGovernanceImpacts(raw governanceRaw, requests []classification.ImpactRequest) ([]classification.ReferenceImpact, error) {
	impacts := make([]classification.ReferenceImpact, 0, len(requests))
	for _, request := range requests {
		query, err := governanceImpactQuery(request.Kind)
		if err != nil {
			return nil, err
		}
		var row *governanceImpactRow
		if err := raw(query, request.ID).Scan(&row); err != nil {
			return nil, gerror.Wrapf(err, "query gallery %s governance impact", request.Kind)
		}
		if row == nil {
			return nil, gerror.Newf("gallery governance impact query returned no row for %s %s", request.Kind, request.ID)
		}
		impacts = append(impacts, classification.ReferenceImpact{
			Kind: request.Kind, ID: request.ID, Exists: row.Exists, Status: classification.Status(row.Status),
			DirectChildIDs: append([]string(nil), row.DirectChildIDs...), AssignmentCount: row.AssignmentCount,
			PrimaryCount: row.PrimaryCount, AliasCount: row.AliasCount, ReplacementCount: row.ReplacementCount,
			HistoricalCount: row.HistoricalCount,
		})
	}
	return impacts, nil
}

func governanceImpactQuery(kind classification.GovernIdentityKind) (string, error) {
	switch kind {
	case classification.GovernCategory:
		return `
WITH requested AS (SELECT ?::uuid AS id)
SELECT requested.id::text AS id,
       category.id IS NOT NULL AS exists,
       COALESCE(category.status, '') AS status,
       ARRAY(SELECT child.id::text FROM gallery_categories child WHERE child.parent_id = requested.id ORDER BY child.id)::text[] AS direct_child_ids,
       ((SELECT COUNT(*) FROM gallery_submission_category_assignments assignment WHERE assignment.category_id = requested.id) +
        (SELECT COUNT(*) FROM gallery_image_category_assignments assignment WHERE assignment.category_id = requested.id))::bigint AS assignment_count,
       ((SELECT COUNT(*) FROM gallery_submission_primary_categories primary_assignment WHERE primary_assignment.category_id = requested.id) +
        (SELECT COUNT(*) FROM gallery_image_primary_categories primary_assignment WHERE primary_assignment.category_id = requested.id))::bigint AS primary_count,
       0::bigint AS alias_count,
       (SELECT COUNT(*) FROM gallery_categories source WHERE source.replacement_id = requested.id)::bigint AS replacement_count,
       0::bigint AS historical_count
FROM requested
LEFT JOIN gallery_categories category ON category.id = requested.id`, nil
	case classification.GovernFacet:
		return `
WITH requested AS (SELECT ?::uuid AS id)
SELECT requested.id::text AS id,
       facet.id IS NOT NULL AS exists,
       COALESCE(facet.status, '') AS status,
       ARRAY[]::text[] AS direct_child_ids,
       0::bigint AS assignment_count,
       0::bigint AS primary_count,
       0::bigint AS alias_count,
       (SELECT COUNT(*) FROM gallery_facets source WHERE source.replacement_id = requested.id)::bigint AS replacement_count,
       (SELECT COUNT(*) FROM gallery_classification_policy_profiles policy
        WHERE EXISTS (
            SELECT 1 FROM jsonb_array_elements(COALESCE(policy.document->'facets', '[]'::jsonb)) item
            WHERE item->>'facetId' = requested.id::text
        ))::bigint AS historical_count
FROM requested
LEFT JOIN gallery_facets facet ON facet.id = requested.id`, nil
	case classification.GovernFacetValue:
		return `
WITH requested AS (SELECT ?::uuid AS id)
SELECT requested.id::text AS id,
       facet_value.id IS NOT NULL AS exists,
       COALESCE(facet_value.status, '') AS status,
       ARRAY(SELECT child.id::text FROM gallery_facet_values child WHERE child.parent_id = requested.id ORDER BY child.id)::text[] AS direct_child_ids,
       ((SELECT COUNT(*) FROM gallery_submission_facet_assignments assignment WHERE assignment.facet_value_id = requested.id) +
        (SELECT COUNT(*) FROM gallery_image_facet_assignments assignment WHERE assignment.facet_value_id = requested.id))::bigint AS assignment_count,
       0::bigint AS primary_count,
       0::bigint AS alias_count,
       (SELECT COUNT(*) FROM gallery_facet_values source WHERE source.replacement_id = requested.id)::bigint AS replacement_count,
       0::bigint AS historical_count
FROM requested
LEFT JOIN gallery_facet_values facet_value ON facet_value.id = requested.id`, nil
	case classification.GovernTag:
		return `
WITH requested AS (SELECT ?::uuid AS id)
SELECT requested.id::text AS id,
       tag.id IS NOT NULL AS exists,
       COALESCE(tag.status, '') AS status,
       ARRAY[]::text[] AS direct_child_ids,
       ((SELECT COUNT(*) FROM gallery_submission_tag_assignments assignment WHERE assignment.tag_id = requested.id) +
        (SELECT COUNT(*) FROM gallery_image_tag_assignments assignment WHERE assignment.tag_id = requested.id))::bigint AS assignment_count,
       0::bigint AS primary_count,
       (SELECT COUNT(*) FROM gallery_tag_lookup_entries entry WHERE entry.target_tag_id = requested.id AND entry.kind = 'alias')::bigint AS alias_count,
       (SELECT COUNT(*) FROM gallery_tags source WHERE source.replacement_id = requested.id)::bigint AS replacement_count,
       (SELECT COUNT(*) FROM gallery_tag_proposals proposal WHERE proposal.resolved_tag_id = requested.id)::bigint AS historical_count
FROM requested
LEFT JOIN gallery_tags tag ON tag.id = requested.id`, nil
	default:
		return "", fmt.Errorf("unsupported gallery governance identity kind %q", kind)
	}
}

func classificationGovernanceImpactToken(requests []classification.ImpactRequest, impacts []classification.ReferenceImpact) string {
	byKey := make(map[string]classification.ReferenceImpact, len(impacts))
	for _, impact := range impacts {
		children := append([]string(nil), impact.DirectChildIDs...)
		sort.Strings(children)
		impact.DirectChildIDs = children
		byKey[governanceImpactKey(impact.Kind, impact.ID)] = impact
	}
	hash := sha256.New()
	for _, request := range requests {
		impact := byKey[governanceImpactKey(request.Kind, request.ID)]
		writeGovernanceTokenPart(hash,
			string(request.Kind), request.ID, strconv.FormatBool(impact.Exists), string(impact.Status),
			strconv.FormatInt(impact.AssignmentCount, 10), strconv.FormatInt(impact.PrimaryCount, 10),
			strconv.FormatInt(impact.AliasCount, 10), strconv.FormatInt(impact.ReplacementCount, 10),
			strconv.FormatInt(impact.HistoricalCount, 10), strconv.Itoa(len(impact.DirectChildIDs)),
		)
		writeGovernanceTokenPart(hash, impact.DirectChildIDs...)
	}
	return hex.EncodeToString(hash.Sum(nil))
}

func governanceImpactKey(kind classification.GovernIdentityKind, id string) string {
	return string(kind) + "\x00" + id
}

type governanceTokenWriter interface{ Write([]byte) (int, error) }

func writeGovernanceTokenPart(writer governanceTokenWriter, values ...string) {
	for _, value := range values {
		_, _ = writer.Write([]byte(value))
		_, _ = writer.Write([]byte{0})
	}
}

func (p *PG) ExecuteClassificationGovernance(ctx context.Context, operator string, request classification.GovernFactRequest, plan classification.GovernancePlan) (uint64, error) {
	if request.CatalogRevision == 0 || request.CatalogRevision != plan.ExpectedCatalogRevision ||
		request.RequestToken == "" || request.RequestToken != plan.ExpectedRequestToken ||
		(len(request.Impacts) != 0 && plan.ExpectedImpactToken == "") {
		return 0, galleryerr.Conflict("classification_governance")
	}
	var nextRevision uint64
	err := p.db.Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		tx = tx.Ctx(ctx)
		if _, err := tx.Ctx(ctx).Exec(`SET TRANSACTION ISOLATION LEVEL REPEATABLE READ`); err != nil {
			return gerror.Wrap(err, "start gallery governance transaction")
		}
		catalog, err := tx.GetOne(`
SELECT id::text AS id, revision
FROM gallery_classification_catalogs
WHERE catalog_key = 'gallery'
FOR UPDATE`)
		if err != nil {
			return gerror.Wrap(err, "lock gallery classification catalog")
		}
		if len(catalog) == 0 || catalog["revision"].Uint64() != plan.ExpectedCatalogRevision {
			return galleryerr.Conflict("classification_revision")
		}
		impacts, err := loadClassificationGovernanceImpacts(tx.Raw, request.Impacts)
		if err != nil {
			return err
		}
		if len(request.Impacts) != 0 && classificationGovernanceImpactToken(request.Impacts, impacts) != plan.ExpectedImpactToken {
			return galleryerr.Conflict("classification_impact")
		}
		for _, step := range plan.Steps {
			before, err := tx.GetAll(`SELECT ?::text AS kind,?::text AS node_id UNION SELECT 'facet_value',id::text FROM gallery_facet_values WHERE ?='facet' AND facet_id=?::uuid`, string(step.IdentityKind), step.SourceID, string(step.IdentityKind), step.SourceID)
			if err != nil {
				return err
			}
			if err := executeClassificationGovernanceStep(ctx, tx, step); err != nil {
				return err
			}
			for _, row := range before {
				kind, id := row["kind"].String(), row["node_id"].String()
				exists, err := tx.GetValue(`SELECT EXISTS(SELECT 1 FROM gallery_classification_presentation WHERE kind=? AND node_id=?::uuid)`, kind, id)
				if err != nil {
					return err
				}
				if !exists.Bool() {
					if err = p.clearReferencesTx(ctx, tx, "gallery-classification-cover", kind+":"+id); err != nil {
						return err
					}
				}
			}
		}
		revisionRecord, err := tx.GetOne(`
UPDATE gallery_classification_catalogs
SET revision = revision + 1, updated_at = NOW()
WHERE id = ?::uuid AND revision = ?
RETURNING revision`, catalog["id"].String(), plan.ExpectedCatalogRevision)
		if err != nil {
			return gerror.Wrap(err, "advance gallery classification revision")
		}
		if len(revisionRecord) == 0 {
			return galleryerr.Conflict("classification_revision")
		}
		nextRevision = revisionRecord["revision"].Uint64()
		payload, err := json.Marshal(map[string]any{
			"operator": operator,
			"steps":    plan.Steps,
		})
		if err != nil {
			return gerror.Wrap(err, "encode gallery classification outbox payload")
		}
		if err := p.enqueueClassificationRefresh(
			ctx, tx, catalog["id"].String(), nextRevision,
			"classification.governance.applied", payload,
		); err != nil {
			return gerror.Wrap(err, "enqueue gallery classification refresh")
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return nextRevision, nil
}
