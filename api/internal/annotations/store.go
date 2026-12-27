package annotations

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/lib/pq"
)

type Reader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

type State struct {
	ImageID       string    `json:"imageId"`
	AssetID       string    `json:"assetId"`
	Revision      int64     `json:"revision"`
	Status        string    `json:"status"`
	Document      Document  `json:"document"`
	Source        string    `json:"source"`
	Preview       string    `json:"-"`
	Batch         string    `json:"-"`
	Operation     string    `json:"-"`
	Version       string    `json:"-"`
	PublicID      string    `json:"-"`
	Width, Height int       `json:"-"`
	UpdatedAt     time.Time `json:"-"`
	Eligible      bool      `json:"-"`
}

type Change struct {
	Operation, Operator, Batch, Source, Preview, Status string
	Document                                            Document
}

func LoadVocabulary(ctx context.Context, db Reader) (*Vocabulary, error) {
	rows, err := db.QueryContext(ctx, `
SELECT key,name,dimension,branch,aliases,implies,definition,person,display_group,tier,ordinal,
       COALESCE(facet_value_id::text,''),vocabulary_version
FROM gallery_annotation_terms WHERE enabled ORDER BY key`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var terms []Term
	var version string
	for rows.Next() {
		var t Term
		var current string
		if err := rows.Scan(&t.Key, &t.Name, &t.Dimension, &t.Branch, pq.Array(&t.Aliases), pq.Array(&t.Implies),
			&t.Definition, &t.Person, &t.Group, &t.Tier, &t.Ordinal, &t.ValueID, &current); err != nil {
			return nil, err
		}
		if version != "" && current != version {
			return nil, ErrConflict
		}
		version = current
		terms = append(terms, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return NewVocabulary(terms, version)
}

// Image locks serialize import, administrative edits and withdrawal with
// metadata updates. A replaced asset starts with no observations.
func Load(ctx context.Context, db Reader, id string, lock bool) (State, error) {
	// Take the lock in a separate statement. Under READ COMMITTED a joined
	// SELECT FOR UPDATE can otherwise see the annotation pointer from before
	// a competing writer committed while we were waiting for the image lock.
	if lock {
		var locked int
		if err := db.QueryRowContext(ctx, "SELECT 1 FROM gallery_images WHERE id=$1::uuid FOR UPDATE", id).Scan(&locked); err != nil {
			return State{}, err
		}
	}
	const query = `
SELECT i.id::text,i.asset_id::text,i.public_id,i.width,i.height,i.updated_at,
       (i.processing_state='ready' AND i.review_state IN ('approved','not_required')
        AND i.publication_state='published' AND i.safety_state='safe' AND i.public_rendition_ready),
       COALESCE(c.revision,0), COALESCE(h.status,'unmarked'),COALESCE(h.source,''),
       COALESCE(h.preview_sha256,''),COALESCE(h.batch_id,''),COALESCE(h.operation,''),
       COALESCE(h.vocabulary_version,''),COALESCE(h.document,'{}'::jsonb)
FROM gallery_images i LEFT JOIN gallery_image_annotations c ON c.image_id=i.id
LEFT JOIN gallery_annotation_history h ON h.image_id=c.image_id AND h.revision=c.revision AND h.asset_id=i.asset_id
WHERE i.id=$1::uuid AND i.review_state IN ('approved','not_required') AND i.publication_state<>'deleted'`
	var s State
	var data []byte
	err := db.QueryRowContext(ctx, query, id).Scan(&s.ImageID, &s.AssetID, &s.PublicID, &s.Width, &s.Height, &s.UpdatedAt, &s.Eligible,
		&s.Revision, &s.Status, &s.Source, &s.Preview, &s.Batch, &s.Operation, &s.Version, &data)
	if err != nil {
		return State{}, err
	}
	s.Document = Document{Scene: []string{}, Subjects: []Subject{}}
	if err := json.Unmarshal(data, &s.Document); err != nil {
		return State{}, err
	}
	return s, nil
}

func Save(ctx context.Context, tx *sql.Tx, previous State, v *Vocabulary, change Change) error {
	links, err := v.Links(change.Document)
	if err != nil {
		return err
	}
	if change.Operator == "" || change.Batch == "" || (len(links) == 0 && change.Status != "unmarked") {
		return ErrInvalid
	}
	if change.Document.Scene == nil {
		change.Document.Scene = []string{}
	}
	if change.Document.Subjects == nil {
		change.Document.Subjects = []Subject{}
	}
	data, err := json.Marshal(change.Document)
	if err != nil {
		return err
	}
	revision := previous.Revision + 1
	_, err = tx.ExecContext(ctx, `
INSERT INTO gallery_annotation_history
(image_id,asset_id,revision,batch_id,operation,operator_id,preview_sha256,source,vocabulary_version,status,document)
VALUES ($1::uuid,$2::uuid,$3,$4,$5,$6,$7,$8,$9,$10,$11::jsonb)`, previous.ImageID, previous.AssetID, revision,
		change.Batch, change.Operation, change.Operator, change.Preview, change.Source, v.Version, change.Status, string(data))
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `
INSERT INTO gallery_image_annotations(image_id,revision) VALUES ($1::uuid,$2)
ON CONFLICT(image_id) DO UPDATE SET revision=excluded.revision
WHERE gallery_image_annotations.revision=$3`, previous.ImageID, revision, previous.Revision)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return ErrConflict
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM gallery_annotation_links WHERE image_id=$1::uuid", previous.ImageID); err != nil {
		return err
	}
	if len(links) == 0 {
		return nil
	}
	encoded, err := json.Marshal(links)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
INSERT INTO gallery_annotation_links(image_id,slot,position,term_key,inferred)
SELECT $1::uuid,slot,position,key,inferred
FROM jsonb_to_recordset($2::jsonb) AS link(slot integer,position text,key text,inferred boolean)`, previous.ImageID, string(encoded))
	return err
}

func Edit(ctx context.Context, db *sql.DB, operator, batch string, expected State, doc Document) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	current, err := Load(ctx, tx, expected.ImageID, true)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrConflict
	}
	if err != nil {
		return err
	}
	if current.Revision != expected.Revision || current.AssetID != expected.AssetID {
		return ErrConflict
	}
	v, err := LoadVocabulary(ctx, tx)
	if err != nil {
		return err
	}
	if len(v.Terms) == 0 || v.Version != expected.Version {
		return ErrConflict
	}
	status := "edited"
	if len(doc.Scene) == 0 && len(doc.Subjects) == 0 {
		status = "unmarked"
	}
	if err := Save(ctx, tx, current, v, Change{Operation: "edit", Operator: operator, Batch: batch, Status: status,
		Document: doc, Source: "manual", Preview: current.Preview}); err != nil {
		return err
	}
	return tx.Commit()
}
