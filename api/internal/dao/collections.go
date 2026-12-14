package dao

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/yueli-official/gallery/api/internal/collection"
	"github.com/yueli-official/gallery/api/internal/galleryerr"
	"github.com/yueli-official/gallery/api/internal/model"
)

func (p *PG) FindSingleton(ctx context.Context, kind, ownerID string) (*model.Collection, error) {
	return p.collection(ctx, `c.kind = ? AND c.owner_id = ?`, kind, ownerID)
}

func (p *PG) CreateCollection(ctx context.Context, input collection.CreateInput) (*model.Collection, error) {
	const query = `
INSERT INTO gallery_collections (id, kind, resource_kind, owner_kind, owner_id, visibility, name, description)
VALUES (?::uuid, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (owner_id) WHERE kind = 'gallery.favorites'
DO UPDATE SET updated_at = gallery_collections.updated_at
RETURNING id::text AS id, kind, resource_kind, owner_kind, owner_id, visibility, name, description, version, created_at, updated_at`
	record, err := p.db.GetOne(ctx, query, newIdentifier(), input.Kind, input.ResourceKind, input.OwnerKind, input.OwnerID, input.Visibility, input.Name, input.Description)
	if err != nil {
		return nil, gerror.Wrap(err, "create gallery collection")
	}
	return recordAs[model.Collection](record)
}

func (p *PG) OwnedCollection(ctx context.Context, id, ownerID string) (*model.Collection, error) {
	return p.collection(ctx, `c.id = ?::uuid AND c.owner_id = ?`, id, ownerID)
}

func (p *PG) MutateMembers(ctx context.Context, id string, expectedVersion int64, add, remove []string) (*model.Collection, error) {
	var value *model.Collection
	err := p.db.Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		tx = tx.Ctx(ctx)
		locked, err := tx.GetOne(`SELECT version FROM gallery_collections WHERE id = ?::uuid FOR UPDATE`, id)
		if err != nil {
			return gerror.Wrap(err, "lock gallery collection")
		}
		if len(locked) == 0 {
			return galleryerr.NotFound("collection", id)
		}
		if locked["version"].Int64() != expectedVersion {
			return galleryerr.Conflict("collection_version")
		}
		for _, imageID := range add {
			if _, err := tx.Ctx(ctx).Exec(`INSERT INTO gallery_collection_members (collection_id, image_id) VALUES (?::uuid, ?::uuid) ON CONFLICT DO NOTHING`, id, imageID); err != nil {
				return gerror.Wrap(err, "add gallery collection member")
			}
		}
		for _, imageID := range remove {
			if _, err := tx.Ctx(ctx).Exec(`DELETE FROM gallery_collection_members WHERE collection_id = ?::uuid AND image_id = ?::uuid`, id, imageID); err != nil {
				return gerror.Wrap(err, "remove gallery collection member")
			}
		}
		record, err := tx.GetOne(`
UPDATE gallery_collections SET version = version + 1, updated_at = NOW()
WHERE id = ?::uuid
RETURNING id::text AS id, kind, resource_kind, owner_kind, owner_id, visibility, name, description, version, created_at, updated_at`, id)
		if err != nil {
			return gerror.Wrap(err, "bump gallery collection version")
		}
		value, err = recordAs[model.Collection](record)
		return err
	})
	return value, err
}

func (p *PG) Collectable(ctx context.Context, ids []string) (map[string]bool, error) {
	result := make(map[string]bool, len(ids))
	if len(ids) == 0 {
		return result, nil
	}
	var rows []struct {
		ID string `orm:"id"`
	}
	query := `SELECT i.id::text AS id FROM gallery_images i WHERE i.id = ANY(?::uuid[]) AND ` + eligibleImage
	if err := p.db.Ctx(ctx).Raw(query, uuidArrayLiteral(ids)).Scan(&rows); err != nil {
		return nil, gerror.Wrap(err, "validate collectable gallery images")
	}
	for _, row := range rows {
		result[row.ID] = true
	}
	return result, nil
}

func (p *PG) FavoritesDetail(ctx context.Context, id string, page, size int, order string) (*model.CollectionDetail, error) {
	value, err := p.collection(ctx, `c.id = ?::uuid`, id)
	if err != nil || value == nil {
		return nil, err
	}
	count, err := p.db.GetValue(ctx, `
SELECT COUNT(*) FROM gallery_collection_members member
JOIN gallery_images i ON i.id = member.image_id
WHERE member.collection_id = ?::uuid AND `+eligibleImage, id)
	if err != nil {
		return nil, gerror.Wrap(err, "count eligible favorite images")
	}
	orders := map[string]string{
		"newest": "member.added_at DESC, i.id DESC", "oldest": "member.added_at ASC, i.id ASC",
		"title_asc": "LOWER(i.title) ASC, i.id ASC", "title_desc": "LOWER(i.title) DESC, i.id DESC",
	}
	query := imageCardSelect + `
JOIN gallery_collection_members member ON member.image_id = i.id
WHERE member.collection_id = ?::uuid AND ` + eligibleImage + `
ORDER BY ` + orders[order] + ` LIMIT ? OFFSET ?`
	images, err := p.cards(ctx, query, id, size, (page-1)*size)
	if err != nil {
		return nil, err
	}
	value.ItemCount = count.Int()
	return &model.CollectionDetail{Collection: *value, Images: images}, nil
}

func (p *PG) collection(ctx context.Context, where string, args ...any) (*model.Collection, error) {
	query := `
SELECT c.id::text AS id, c.kind, c.resource_kind, c.owner_kind, c.owner_id, c.visibility,
       c.name, c.description, c.version, c.created_at, c.updated_at,
       (SELECT COUNT(*) FROM gallery_collection_members member WHERE member.collection_id = c.id)::int AS item_count
FROM gallery_collections c
WHERE ` + where
	var value *model.Collection
	if err := p.db.Ctx(ctx).Raw(query, args...).Scan(&value); err != nil {
		return nil, gerror.Wrap(err, "query gallery collection")
	}
	return value, nil
}
