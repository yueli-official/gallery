package dao

import (
	"context"
	"fmt"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"

	"github.com/yueli-official/foundation/go/classification"
	"github.com/yueli-official/gallery/api/internal/galleryerr"
)

func executeClassificationGovernanceStep(ctx context.Context, tx gdb.TX, step classification.GovernStep) error {
	switch step.Kind {
	case classification.GovernChangeStatus:
		return changeClassificationStatus(ctx, tx, step)
	case classification.GovernMoveChild:
		return moveClassificationChild(ctx, tx, step)
	case classification.GovernMigrateAssignments:
		return migrateClassificationAssignments(ctx, tx, step)
	case classification.GovernMigratePrimary:
		return migrateClassificationPrimary(ctx, tx, step)
	case classification.GovernMigrateAliases:
		return migrateClassificationAliases(ctx, tx, step)
	case classification.GovernSetReplacement:
		return setClassificationReplacement(ctx, tx, step)
	case classification.GovernClearPrimaryAssignments:
		return clearClassificationPrimary(ctx, tx, step)
	case classification.GovernDeleteAssignments:
		return deleteClassificationAssignments(ctx, tx, step)
	case classification.GovernDeleteAliases:
		return deleteClassificationAliases(ctx, tx, step)
	case classification.GovernDeleteReferences:
		return deleteClassificationReferences(ctx, tx, step)
	case classification.GovernDeleteIdentity:
		return deleteClassificationIdentity(ctx, tx, step)
	default:
		return fmt.Errorf("unsupported gallery governance step %q", step.Kind)
	}
}

func changeClassificationStatus(ctx context.Context, tx gdb.TX, step classification.GovernStep) error {
	query, args, err := classificationStatusUpdateStatement(step)
	if err != nil {
		return err
	}
	return execRequired(ctx, tx, query, args...)
}

func classificationStatusUpdateStatement(step classification.GovernStep) (string, []any, error) {
	table, err := classificationIdentityTable(step.IdentityKind)
	if err != nil {
		return "", nil, err
	}
	setClause := "status = ?, updated_at = NOW()"
	if step.IdentityKind != classification.GovernTag && step.Status == classification.StatusActive {
		setClause += ", first_activated_at = COALESCE(first_activated_at, NOW())"
	}
	return `UPDATE ` + table + ` SET ` + setClause + ` WHERE id = ?::uuid AND status <> 'replaced'`, []any{step.Status, step.SourceID}, nil
}

func moveClassificationChild(ctx context.Context, tx gdb.TX, step classification.GovernStep) error {
	var table string
	switch step.IdentityKind {
	case classification.GovernCategory:
		table = "gallery_categories"
	case classification.GovernFacetValue:
		table = "gallery_facet_values"
	default:
		return fmt.Errorf("unsupported gallery child move kind %q", step.IdentityKind)
	}
	return execRequired(ctx, tx, `UPDATE `+table+` SET parent_id = NULLIF(?, '')::uuid, updated_at = NOW() WHERE id = ?::uuid`, step.ParentID, step.SourceID)
}

func migrateClassificationAssignments(ctx context.Context, tx gdb.TX, step classification.GovernStep) error {
	var statements []string
	switch step.IdentityKind {
	case classification.GovernCategory:
		statements = []string{
			`INSERT INTO gallery_submission_category_assignments (submission_id, category_id) SELECT submission_id, ?::uuid FROM gallery_submission_category_assignments WHERE category_id = ?::uuid ON CONFLICT DO NOTHING`,
			`INSERT INTO gallery_image_category_assignments (image_id, category_id) SELECT image_id, ?::uuid FROM gallery_image_category_assignments WHERE category_id = ?::uuid ON CONFLICT DO NOTHING`,
			`DELETE FROM gallery_submission_category_assignments WHERE category_id = ?::uuid`,
			`DELETE FROM gallery_image_category_assignments WHERE category_id = ?::uuid`,
		}
	case classification.GovernFacetValue:
		statements = []string{
			`INSERT INTO gallery_submission_facet_assignments (submission_id, facet_value_id) SELECT submission_id, ?::uuid FROM gallery_submission_facet_assignments WHERE facet_value_id = ?::uuid ON CONFLICT DO NOTHING`,
			`INSERT INTO gallery_image_facet_assignments (image_id, facet_value_id) SELECT image_id, ?::uuid FROM gallery_image_facet_assignments WHERE facet_value_id = ?::uuid ON CONFLICT DO NOTHING`,
			`DELETE FROM gallery_submission_facet_assignments WHERE facet_value_id = ?::uuid`,
			`DELETE FROM gallery_image_facet_assignments WHERE facet_value_id = ?::uuid`,
		}
	case classification.GovernTag:
		statements = []string{
			`INSERT INTO gallery_submission_tag_assignments (submission_id, tag_id) SELECT submission_id, ?::uuid FROM gallery_submission_tag_assignments WHERE tag_id = ?::uuid ON CONFLICT DO NOTHING`,
			`INSERT INTO gallery_image_tag_assignments (image_id, tag_id) SELECT image_id, ?::uuid FROM gallery_image_tag_assignments WHERE tag_id = ?::uuid ON CONFLICT DO NOTHING`,
			`DELETE FROM gallery_submission_tag_assignments WHERE tag_id = ?::uuid`,
			`DELETE FROM gallery_image_tag_assignments WHERE tag_id = ?::uuid`,
		}
	default:
		return fmt.Errorf("unsupported gallery assignment migration kind %q", step.IdentityKind)
	}
	for index, statement := range statements {
		args := []any{step.SourceID}
		if index < 2 {
			args = []any{step.TargetID, step.SourceID}
		}
		if _, err := tx.Ctx(ctx).Exec(statement, args...); err != nil {
			return gerror.Wrap(err, "migrate gallery classification assignments")
		}
	}
	return nil
}

func migrateClassificationPrimary(ctx context.Context, tx gdb.TX, step classification.GovernStep) error {
	if step.IdentityKind != classification.GovernCategory {
		return fmt.Errorf("unsupported gallery primary migration kind %q", step.IdentityKind)
	}
	for _, table := range []string{"gallery_submission_primary_categories", "gallery_image_primary_categories"} {
		if _, err := tx.Ctx(ctx).Exec(`UPDATE `+table+` SET category_id = ?::uuid WHERE category_id = ?::uuid`, step.TargetID, step.SourceID); err != nil {
			return gerror.Wrap(err, "migrate gallery primary category")
		}
	}
	return nil
}

func migrateClassificationAliases(ctx context.Context, tx gdb.TX, step classification.GovernStep) error {
	if step.IdentityKind != classification.GovernTag {
		return fmt.Errorf("unsupported gallery alias migration kind %q", step.IdentityKind)
	}
	_, err := tx.Ctx(ctx).Exec(`
UPDATE gallery_tag_lookup_entries
SET target_tag_id = ?::uuid
WHERE target_tag_id = ?::uuid AND kind = 'alias'`, step.TargetID, step.SourceID)
	return gerror.Wrap(err, "migrate gallery tag aliases")
}

func setClassificationReplacement(ctx context.Context, tx gdb.TX, step classification.GovernStep) error {
	switch step.IdentityKind {
	case classification.GovernCategory, classification.GovernFacetValue:
		table, err := classificationIdentityTable(step.IdentityKind)
		if err != nil {
			return err
		}
		if _, err := tx.Ctx(ctx).Exec(`UPDATE `+table+` SET replacement_id = ?::uuid, updated_at = NOW() WHERE replacement_id = ?::uuid`, step.TargetID, step.SourceID); err != nil {
			return gerror.Wrap(err, "flatten gallery classification replacements")
		}
		return execRequired(ctx, tx, `UPDATE `+table+` SET parent_id = NULL, status = 'replaced', replacement_id = ?::uuid, updated_at = NOW() WHERE id = ?::uuid`, step.TargetID, step.SourceID)
	case classification.GovernTag:
		if _, err := tx.Ctx(ctx).Exec(`UPDATE gallery_tags SET replacement_id = ?::uuid, updated_at = NOW() WHERE replacement_id = ?::uuid`, step.TargetID, step.SourceID); err != nil {
			return gerror.Wrap(err, "flatten gallery tag replacements")
		}
		if _, err := tx.Ctx(ctx).Exec(`UPDATE gallery_tag_lookup_entries SET target_tag_id = ?::uuid WHERE target_tag_id = ?::uuid AND kind IN ('alias', 'replacement')`, step.TargetID, step.SourceID); err != nil {
			return gerror.Wrap(err, "flatten gallery tag lookup replacements")
		}
		if _, err := tx.Ctx(ctx).Exec(`UPDATE gallery_tag_lookup_entries SET target_tag_id = ?::uuid, source_tag_id = ?::uuid, kind = 'replacement' WHERE target_tag_id = ?::uuid AND kind = 'canonical'`, step.TargetID, step.SourceID, step.SourceID); err != nil {
			return gerror.Wrap(err, "replace gallery canonical tag lookup")
		}
		return execRequired(ctx, tx, `UPDATE gallery_tags SET status = 'replaced', replacement_id = ?::uuid, updated_at = NOW() WHERE id = ?::uuid`, step.TargetID, step.SourceID)
	default:
		return fmt.Errorf("unsupported gallery replacement kind %q", step.IdentityKind)
	}
}

func clearClassificationPrimary(ctx context.Context, tx gdb.TX, step classification.GovernStep) error {
	if step.IdentityKind != classification.GovernCategory {
		return fmt.Errorf("unsupported gallery primary deletion kind %q", step.IdentityKind)
	}
	for _, table := range []string{"gallery_submission_primary_categories", "gallery_image_primary_categories"} {
		if _, err := tx.Ctx(ctx).Exec(`DELETE FROM `+table+` WHERE category_id = ?::uuid`, step.SourceID); err != nil {
			return gerror.Wrap(err, "delete gallery primary category assignments")
		}
	}
	return nil
}

func deleteClassificationAssignments(ctx context.Context, tx gdb.TX, step classification.GovernStep) error {
	var statements []string
	switch step.IdentityKind {
	case classification.GovernCategory:
		statements = []string{
			`DELETE FROM gallery_submission_category_assignments WHERE category_id = ?::uuid`,
			`DELETE FROM gallery_image_category_assignments WHERE category_id = ?::uuid`,
		}
	case classification.GovernFacetValue:
		statements = []string{
			`DELETE FROM gallery_submission_facet_assignments WHERE facet_value_id = ?::uuid`,
			`DELETE FROM gallery_image_facet_assignments WHERE facet_value_id = ?::uuid`,
		}
	case classification.GovernTag:
		statements = []string{
			`DELETE FROM gallery_submission_tag_assignments WHERE tag_id = ?::uuid`,
			`DELETE FROM gallery_image_tag_assignments WHERE tag_id = ?::uuid`,
		}
	default:
		return fmt.Errorf("unsupported gallery assignment deletion kind %q", step.IdentityKind)
	}
	for _, statement := range statements {
		if _, err := tx.Ctx(ctx).Exec(statement, step.SourceID); err != nil {
			return gerror.Wrap(err, "delete gallery classification assignments")
		}
	}
	return nil
}

func deleteClassificationAliases(ctx context.Context, tx gdb.TX, step classification.GovernStep) error {
	if step.IdentityKind != classification.GovernTag {
		return fmt.Errorf("unsupported gallery alias deletion kind %q", step.IdentityKind)
	}
	_, err := tx.Ctx(ctx).Exec(`DELETE FROM gallery_tag_lookup_entries WHERE target_tag_id = ?::uuid AND kind = 'alias'`, step.SourceID)
	return gerror.Wrap(err, "delete gallery tag aliases")
}

func deleteClassificationReferences(ctx context.Context, tx gdb.TX, step classification.GovernStep) error {
	switch step.IdentityKind {
	case classification.GovernCategory, classification.GovernFacetValue:
		table, err := classificationIdentityTable(step.IdentityKind)
		if err != nil {
			return err
		}
		_, err = tx.Ctx(ctx).Exec(`DELETE FROM `+table+` WHERE replacement_id = ?::uuid`, step.SourceID)
		return gerror.Wrap(err, "delete gallery classification replacement references")
	case classification.GovernFacet:
		if _, err := tx.Ctx(ctx).Exec(`DELETE FROM gallery_facets WHERE replacement_id = ?::uuid`, step.SourceID); err != nil {
			return gerror.Wrap(err, "delete gallery facet replacement references")
		}
		_, err := tx.Ctx(ctx).Exec(`
UPDATE gallery_classification_policy_profiles
SET document = jsonb_set(
        document,
        '{facets}',
        COALESCE((
            SELECT jsonb_agg(item)
            FROM jsonb_array_elements(COALESCE(document->'facets', '[]'::jsonb)) item
            WHERE item->>'facetId' <> ?
        ), '[]'::jsonb),
        true
    ),
    policy_revision = policy_revision + 1,
    updated_at = NOW()
WHERE EXISTS (
    SELECT 1
    FROM jsonb_array_elements(COALESCE(document->'facets', '[]'::jsonb)) item
    WHERE item->>'facetId' = ?
)`, step.SourceID, step.SourceID)
		return gerror.Wrap(err, "remove gallery facet policy references")
	case classification.GovernTag:
		if _, err := tx.Ctx(ctx).Exec(`DELETE FROM gallery_tag_proposals WHERE resolved_tag_id = ?::uuid`, step.SourceID); err != nil {
			return gerror.Wrap(err, "delete gallery tag proposal references")
		}
		if _, err := tx.Ctx(ctx).Exec(`
DELETE FROM gallery_tag_lookup_entries
WHERE target_tag_id = ?::uuid
   OR source_tag_id = ?::uuid
   OR source_tag_id IN (SELECT id FROM gallery_tags WHERE replacement_id = ?::uuid)`, step.SourceID, step.SourceID, step.SourceID); err != nil {
			return gerror.Wrap(err, "delete gallery tag lookup references")
		}
		_, err := tx.Ctx(ctx).Exec(`DELETE FROM gallery_tags WHERE replacement_id = ?::uuid`, step.SourceID)
		return gerror.Wrap(err, "delete gallery tag replacement references")
	default:
		return fmt.Errorf("unsupported gallery reference deletion kind %q", step.IdentityKind)
	}
}

func deleteClassificationIdentity(ctx context.Context, tx gdb.TX, step classification.GovernStep) error {
	if _, err := tx.Exec(`DELETE FROM gallery_classification_presentation WHERE kind=? AND node_id=?::uuid`, string(step.IdentityKind), step.SourceID); err != nil {
		return err
	}
	// Presentation is owned by the identity, so deleting a catalog node must also
	// release its selected gallery image.
	switch step.IdentityKind {
	case classification.GovernFacet:
		if _, err := tx.Exec(`DELETE FROM gallery_classification_presentation WHERE kind='facet_value' AND node_id IN (SELECT id FROM gallery_facet_values WHERE facet_id=?::uuid)`, step.SourceID); err != nil {
			return err
		}
	}
	if step.IdentityKind == classification.GovernTag {
		if _, err := tx.Ctx(ctx).Exec(`DELETE FROM gallery_tag_lookup_entries WHERE target_tag_id = ?::uuid OR source_tag_id = ?::uuid`, step.SourceID, step.SourceID); err != nil {
			return gerror.Wrap(err, "delete gallery tag lookup identity")
		}
	}
	table, err := classificationIdentityTable(step.IdentityKind)
	if err != nil {
		return err
	}
	return execRequired(ctx, tx, `DELETE FROM `+table+` WHERE id = ?::uuid`, step.SourceID)
}

func classificationIdentityTable(kind classification.GovernIdentityKind) (string, error) {
	switch kind {
	case classification.GovernCategory:
		return "gallery_categories", nil
	case classification.GovernFacet:
		return "gallery_facets", nil
	case classification.GovernFacetValue:
		return "gallery_facet_values", nil
	case classification.GovernTag:
		return "gallery_tags", nil
	default:
		return "", fmt.Errorf("unsupported gallery classification identity kind %q", kind)
	}
}

func execRequired(ctx context.Context, tx gdb.TX, query string, args ...any) error {
	result, err := tx.Ctx(ctx).Exec(query, args...)
	if err != nil {
		return gerror.Wrap(err, "execute gallery classification governance step")
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return gerror.Wrap(err, "read gallery classification governance result")
	}
	if rows == 0 {
		return galleryerr.Conflict("classification_impact")
	}
	return nil
}
