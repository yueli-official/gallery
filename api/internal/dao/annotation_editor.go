package dao

import (
	"context"
	"database/sql"
	"errors"
	"sort"

	"github.com/yueli-official/gallery/api/internal/annotations"
	"github.com/yueli-official/gallery/api/internal/galleryerr"
	"github.com/yueli-official/gallery/api/internal/model"
)

func (p *PG) AnnotationEditor(ctx context.Context, ids []string) (*model.AnnotationEditor, error) {
	db, err := p.db.Master()
	if err != nil {
		return nil, err
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	v, err := annotations.LoadVocabulary(ctx, tx)
	if err != nil {
		return nil, err
	}
	result := &model.AnnotationEditor{Version: v.Version, Terms: []model.AnnotationTerm{}, Items: []annotations.State{}}
	for _, term := range v.Terms {
		result.Terms = append(result.Terms, model.AnnotationTerm{
			Key: term.Key, Name: term.Name, Group: term.Group, Definition: term.Definition, Aliases: term.Aliases, Person: term.Person,
		})
	}
	sort.Slice(result.Terms, func(i, j int) bool { return result.Terms[i].Key < result.Terms[j].Key })
	for _, id := range ids {
		state, err := annotations.Load(ctx, tx, id, false)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, galleryerr.NotFound("image", id)
		}
		if err != nil {
			return nil, err
		}
		result.Items = append(result.Items, state)
	}
	return result, tx.Commit()
}

func (p *PG) EditAnnotations(ctx context.Context, operator, batch, version string, edit model.AnnotationEdit) error {
	db, err := p.db.Master()
	if err != nil {
		return err
	}
	err = annotations.Edit(ctx, db, operator, batch, annotations.State{ImageID: edit.ImageID, AssetID: edit.AssetID, Revision: edit.Revision, Version: version}, *edit.Document)
	if errors.Is(err, annotations.ErrConflict) {
		return galleryerr.Conflict("image_version")
	}
	if errors.Is(err, annotations.ErrInvalid) {
		return galleryerr.Validation("items", "invalid annotations")
	}
	return err
}
