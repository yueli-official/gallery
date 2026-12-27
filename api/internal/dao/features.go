package dao

import (
	"context"
	"strings"

	"github.com/lib/pq"
	"github.com/yueli-official/foundation/go/classification"
	"github.com/yueli-official/gallery/api/internal/model"
)

// A candidate is tested against the other groups. When intersecting every
// choice, it is tested against the whole selection. A person must satisfy all
// of the requested person groups in a single slot. Scene terms remain global.
func featureMatches(input model.FeatureFilter, counting, all bool) (string, []any) {
	var conditions []string
	var args []any
	for _, group := range input.Groups {
		var alternatives []string
		if counting && !all {
			alternatives = append(alternatives, "term.display_group = ?")
			args = append(args, group.Name)
		}
		if len(group.ImageKeys) > 0 {
			alternatives = append(alternatives, "whole.keys && ?::text[]")
			args = append(args, textArray(group.ImageKeys))
		}
		if len(group.PersonKeys) > 0 {
			alternatives = append(alternatives, "person.keys && ?::text[]")
			args = append(args, textArray(group.PersonKeys))
		}
		conditions = append(conditions, "("+strings.Join(alternatives, " OR ")+")")
	}
	if len(input.Exclude) > 0 {
		exclusions := "?::text[]"
		if counting {
			// Show how many otherwise eligible images the current exclusion hides.
			exclusions = "array_remove(?::text[],term.key)"
		}
		conditions = append(conditions, "NOT (whole.keys && "+exclusions+")")
		args = append(args, textArray(input.Exclude))
	}
	if len(conditions) == 0 {
		return "TRUE", nil
	}
	return strings.Join(conditions, " AND "), args
}

func textArray(values []string) string {
	value, _ := pq.StringArray(values).Value()
	return value.(string)
}

const allFeatureKeys = `whole AS (
    SELECT image_id, array_agg(DISTINCT term_key) AS keys FROM facts GROUP BY image_id
)`
const personFeatureKeys = `LEFT JOIN (
    SELECT image_id, slot, array_agg(term_key) AS keys FROM facts WHERE slot>0 GROUP BY image_id,slot
) person ON person.image_id=whole.image_id`

func applyFeatureFilter(where []string, args []any, input model.FeatureFilter) ([]string, []any) {
	if len(input.Groups) == 0 {
		if len(input.Exclude) > 0 {
			where = append(where, `i.id NOT IN (SELECT image_id FROM gallery_feature_facts WHERE term_key=ANY(?::text[]))`)
			args = append(args, textArray(input.Exclude))
		}
		return where, args
	}
	join := ""
	if input.SamePerson {
		join = personFeatureKeys
	}
	match, params := featureMatches(input, false, false)
	where = append(where, `i.id IN (
    WITH facts AS MATERIALIZED (
        SELECT image_id,slot,term_key FROM gallery_feature_facts WHERE term_key=ANY(?::text[])
    ), `+allFeatureKeys+`
    SELECT whole.image_id FROM whole `+join+` WHERE `+match+`)`)
	args = append(args, textArray(append(append([]string{}, input.Include...), input.Exclude...)))
	return where, append(args, params...)
}

func (p *PG) FeatureTerms(ctx context.Context) ([]model.FeatureTerm, error) {
	var terms []model.FeatureTerm
	err := p.db.Ctx(ctx).Raw("SELECT key, name, display_group, tier, person FROM gallery_feature_terms").Scan(&terms)
	return terms, err
}

func (p *PG) FeatureCandidates(ctx context.Context, input model.ImageQuery, plan classification.FilterPlan) ([]model.FeatureOption, error) {
	filter := input.FeatureFilter
	input.FeatureFilter = model.FeatureFilter{}
	where, args := publicImagePredicates(input, plan)
	match, params := featureMatches(filter, true, input.MatchAll)
	// Read all candidate buckets in one pass, not one scan per vocabulary term.
	cte, join := "", ""
	if len(filter.Groups) > 0 || len(filter.Exclude) > 0 || filter.SamePerson {
		cte = ", " + allFeatureKeys
		join = " JOIN whole ON whole.image_id=f.image_id "
		if filter.SamePerson {
			join += personFeatureKeys
			match += " AND (NOT term.person OR f.slot=person.slot)"
		}
	}
	query := `WITH facts AS MATERIALIZED (
    SELECT fact.image_id, fact.term_key, fact.slot
    FROM gallery_feature_facts fact
    JOIN gallery_images i ON i.id=fact.image_id
    WHERE ` + strings.Join(where, " AND ") + `
)` + cte + `
SELECT term.key,term.name,term.display_group,term.tier,term.person,
       array_to_string(term.aliases,'|') AS alias_list, COUNT(DISTINCT f.image_id) AS count
FROM facts f JOIN gallery_feature_terms term ON term.key=f.term_key ` + join + `
WHERE ` + match + `
GROUP BY term.key,term.name,term.display_group,term.tier,term.person,term.aliases,term.ordinal
ORDER BY term.tier,term.ordinal,term.key`
	var rows []struct {
		model.FeatureOption
		AliasList string `orm:"alias_list"`
	}
	if err := p.db.Ctx(ctx).Raw(query, append(args, params...)...).Scan(&rows); err != nil {
		return nil, err
	}
	values := make([]model.FeatureOption, 0, len(rows))
	for _, row := range rows {
		if row.AliasList != "" {
			row.Aliases = strings.Split(row.AliasList, "|")
		}
		values = append(values, row.FeatureOption)
	}
	return values, nil
}

func (p *PG) featureSubjects(ctx context.Context, id string) ([]model.FeatureSubject, error) {
	var rows []struct {
		Slot                int
		Position, Key, Name string
		Inferred            bool
	}
	err := p.db.Ctx(ctx).Raw(`
SELECT l.slot,l.position,t.key,t.name,l.inferred
FROM gallery_annotation_links l
JOIN gallery_current_annotations a ON a.image_id=l.image_id
JOIN gallery_feature_terms t ON t.term_key=l.term_key
WHERE l.image_id=?::uuid
ORDER BY l.slot,l.inferred,t.tier,t.ordinal,t.key`, id).Scan(&rows)
	if err != nil {
		return nil, err
	}
	result := make([]model.FeatureSubject, 0)
	for _, row := range rows {
		if len(result) == 0 || result[len(result)-1].Slot != row.Slot {
			result = append(result, model.FeatureSubject{Slot: row.Slot, Position: row.Position})
		}
		group := &result[len(result)-1]
		group.Terms = append(group.Terms, model.FeatureLabel{Key: row.Key, Name: row.Name, Inferred: row.Inferred})
	}
	return result, nil
}
