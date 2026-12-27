package annotationimport

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/yueli-official/gallery/api/internal/annotations"
)

type Item struct {
	ID        string    `json:"id"`
	Result    string    `json:"result"`
	Revision  int64     `json:"revision"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type Report struct {
	Batch      string    `json:"batch"`
	Vocabulary string    `json:"vocabulary"`
	Items      []Item    `json:"items"`
	Additional int       `json:"additional"`
	VerifiedAt time.Time `json:"verifiedAt"`
}

func (r Report) Totals() map[string]int {
	counts := map[string]int{}
	for _, item := range r.Items {
		counts[item.Result]++
	}
	return counts
}

// Resolve every mapped ID, label and slug against the actual active directory.
// A changed vocabulary needs an explicit review, never an automatic overwrite.
func (a *Archive) vocabulary(ctx context.Context, tx *sql.Tx, install bool) error {
	rows, err := tx.QueryContext(ctx, "SELECT id::text,slug,name FROM gallery_feature_leaves")
	if err != nil {
		return err
	}
	type leaf struct{ id, name string }
	values := map[string]leaf{}
	for rows.Next() {
		var slug string
		var value leaf
		if err := rows.Scan(&value.id, &slug, &value.name); err != nil {
			rows.Close()
			return err
		}
		values[slug] = value
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var terms []annotations.Term
	for _, term := range a.Vocabulary.Terms {
		if term.ValueSlug != "" {
			mapped, ok := values[term.ValueSlug]
			if !ok || mapped.name != term.Name || (term.ValueID != "" && term.ValueID != mapped.id) {
				return fmt.Errorf("review directory mapping for %s", term.Key)
			}
			term.ValueID = mapped.id
		}
		terms = append(terms, term)
	}
	sort.Slice(terms, func(i, j int) bool { return terms[i].Key < terms[j].Key })
	payload, err := json.Marshal(terms)
	if err != nil {
		return err
	}
	const records = ` FROM jsonb_to_recordset($1::jsonb) AS t(
            key text,name text,dimension text,branch text,aliases text[],implies text[],definition text,
            "valueId" text,person boolean,"displayGroup" text,tier smallint,ordinal integer)`
	const source = `SELECT key,name,dimension,branch,aliases,implies,definition,NULLIF("valueId",'')::uuid AS facet_value_id,
        person,"displayGroup" AS display_group,tier,ordinal,$2::text AS vocabulary_version` + records
	var count, conflicts int
	if err = tx.QueryRowContext(ctx, `WITH incoming AS (`+source+`)
    SELECT (SELECT count(*) FROM gallery_annotation_terms), count(*) FROM incoming i
    FULL OUTER JOIN gallery_annotation_terms t USING(key)
    WHERE t.key IS NULL OR i.key IS NULL OR NOT t.enabled OR
      ROW(t.name,t.dimension,t.branch,t.aliases,t.implies,t.definition,t.facet_value_id,t.person,t.display_group,t.tier,t.ordinal,t.vocabulary_version)
      IS DISTINCT FROM ROW(i.name,i.dimension,i.branch,i.aliases,i.implies,i.definition,i.facet_value_id,i.person,i.display_group,i.tier,i.ordinal,i.vocabulary_version)`,
		string(payload), a.Vocabulary.Version).Scan(&count, &conflicts); err != nil {
		return err
	}
	if count > 0 && conflicts > 0 {
		return errors.New("review vocabulary changes before importing this batch")
	}
	if !install || count > 0 {
		return nil
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO gallery_annotation_terms
    (key,name,dimension,branch,aliases,implies,definition,facet_value_id,person,display_group,tier,ordinal,vocabulary_version) `+source, string(payload), a.Vocabulary.Version)
	return err
}

func (a *Archive) classify(ctx context.Context, tx *sql.Tx, e Entry, lock bool) (annotations.State, Item, error) {
	s, err := annotations.Load(ctx, tx, e.ID, lock)
	item := Item{ID: e.ID, Revision: s.Revision, UpdatedAt: s.UpdatedAt}
	switch {
	case errors.Is(err, sql.ErrNoRows):
		item.Result = "missing"
	case err != nil:
		return s, item, err
	case !s.Eligible:
		item.Result = "hidden"
	case s.AssetID != e.AssetID || s.Width != e.Width || s.Height != e.Height || s.PublicID != e.PublicID:
		item.Result = "changed"
	case s.Operation == "import" && s.Batch == a.Digest && s.Preview == e.Preview:
		item.Result = "unchanged"
	case s.Operation == "edit":
		item.Result = "manual_conflict"
	case s.Status != "unmarked":
		item.Result = "existing_conflict"
	default:
		var used bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM gallery_annotation_history
        WHERE image_id=$1::uuid AND batch_id=$2 AND operation='import')`, e.ID, a.Digest).Scan(&used); err != nil {
			return s, item, err
		}
		if used {
			item.Result = "withdrawn"
		} else {
			item.Result = "new"
		}
	}
	return s, item, nil
}

func (a *Archive) report() Report {
	return Report{Batch: a.Digest, Vocabulary: a.Vocabulary.Version, Items: make([]Item, 0, len(a.Entries))}
}

func (a *Archive) Preview(ctx context.Context, db *sql.DB) (Report, error) {
	r := a.report()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return r, err
	}
	defer tx.Rollback()
	if err = a.vocabulary(ctx, tx, false); err != nil {
		return r, err
	}
	for _, e := range a.Entries {
		_, item, err := a.classify(ctx, tx, e, false)
		if err != nil {
			return r, err
		}
		r.Items = append(r.Items, item)
	}
	return r, tx.Commit()
}

// Apply requires an explicit preview and rechecks all affected versions under
// row locks. Replaying a batch never overwrites a later revision.
func (a *Archive) Apply(ctx context.Context, db *sql.DB, preview Report, operator string) (Report, error) {
	r := a.report()
	if operator == "" || preview.Batch != a.Digest || preview.Vocabulary != a.Vocabulary.Version || len(preview.Items) != len(a.Entries) {
		return r, errors.New("matching preview and operator are required")
	}
	for i, e := range a.Entries {
		if preview.Items[i].ID != e.ID {
			return r, errors.New("preview image sequence changed")
		}
	}
	r.VerifiedAt, r.Additional = preview.VerifiedAt, preview.Additional
	if preview.Totals()["new"] == 0 {
		r.Items = append(r.Items, preview.Items...)
		return r, nil
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return r, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtext('gallery:annotation-vocabulary'))"); err != nil {
		return r, err
	}
	if err = a.vocabulary(ctx, tx, true); err != nil {
		return r, err
	}
	if err = tx.Commit(); err != nil {
		return r, err
	}
	for i, e := range a.Entries {
		if preview.Items[i].Result != "new" {
			r.Items = append(r.Items, preview.Items[i])
			continue
		}
		item, err := a.applyEntry(ctx, db, e, preview.Items[i], operator)
		if err != nil {
			return r, fmt.Errorf("apply entry %d: %w", i+1, err)
		}
		r.Items = append(r.Items, item)
	}
	return r, nil
}

func (a *Archive) applyEntry(ctx context.Context, db *sql.DB, e Entry, expected Item, operator string) (Item, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Item{}, err
	}
	defer tx.Rollback()
	s, item, err := a.classify(ctx, tx, e, true)
	if err != nil || item.Result != "new" {
		return item, err
	}
	if expected.Result != "new" || s.Revision != expected.Revision || !s.UpdatedAt.Equal(expected.UpdatedAt) {
		item.Result = "version_conflict"
		return item, nil
	}
	status := "marked"
	if e.Review {
		status = "review"
	}
	if err = annotations.Save(ctx, tx, s, a.Vocabulary, annotations.Change{Operation: "import", Operator: operator,
		Batch: a.Digest, Status: status, Source: e.Source, Preview: e.Preview, Document: e.Document}); err != nil {
		return item, err
	}
	item.Result = "imported"
	item.Revision++
	return item, tx.Commit()
}

func (a *Archive) Withdraw(ctx context.Context, db *sql.DB, operator string) (Report, error) {
	r := a.report()
	if operator == "" {
		return r, errors.New("operator required")
	}
	for i, e := range a.Entries {
		item, err := a.withdrawEntry(ctx, db, e, operator)
		if err != nil {
			return r, fmt.Errorf("withdraw entry %d: %w", i+1, err)
		}
		r.Items = append(r.Items, item)
	}
	return r, nil
}

func (a *Archive) withdrawEntry(ctx context.Context, db *sql.DB, e Entry, operator string) (Item, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Item{}, err
	}
	defer tx.Rollback()
	s, err := annotations.Load(ctx, tx, e.ID, true)
	item := Item{ID: e.ID, Revision: s.Revision, UpdatedAt: s.UpdatedAt, Result: "preserved"}
	if errors.Is(err, sql.ErrNoRows) {
		return item, nil
	}
	if err != nil {
		return item, err
	}
	if s.Operation != "import" || s.Batch != a.Digest || s.AssetID != e.AssetID || s.Preview != e.Preview || s.Version != a.Vocabulary.Version {
		return item, nil
	}
	// Only unmarked images are accepted on import. The prior version has no links.
	if err = annotations.Save(ctx, tx, s, a.Vocabulary, annotations.Change{Operation: "withdraw", Operator: operator, Batch: a.Digest,
		Source: s.Source, Preview: s.Preview, Status: "unmarked", Document: annotations.Document{Scene: []string{}, Subjects: []annotations.Subject{}}}); err != nil {
		return item, err
	}
	item.Result = "withdrawn"
	item.Revision++
	return item, tx.Commit()
}
