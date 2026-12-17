// Package commentexport reads a single snapshot of the retired Gallery comment table.
package commentexport

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/yueli-official/foundation/go/identifier"
	"github.com/yueli-official/gallery/api/internal/gallery"
)

// Export deliberately never selects email, IP or user agent. Non-public images
// can be republished; the live Gallery gate still controls access to their threads.
const snapshot = `
 SELECT c.id::text, c.image_id::text, i.title, COALESCE(c.parent_id::text, ''),
        c.user_key, c.author_name, c.content, c.status, c.created_at, c.updated_at
 FROM gallery_comments c
 JOIN gallery_images i ON i.id=c.image_id
 LEFT JOIN gallery_comments p ON p.id=c.parent_id AND p.image_id=c.image_id
 WHERE c.deleted_at IS NULL AND (c.parent_id IS NULL OR (p.id IS NOT NULL AND p.deleted_at IS NULL))
 ORDER BY c.image_id, c.parent_id IS NOT NULL, c.created_at, c.id`

type record struct {
	Site          string    `json:"site"`
	ResourceType  string    `json:"resourceType"`
	ResourceID    string    `json:"resourceId"`
	ResourceTitle string    `json:"resourceTitle"`
	ID            string    `json:"id"`
	ParentID      string    `json:"parentId"`
	UserKey       string    `json:"userKey"`
	AuthorName    string    `json:"authorName"`
	Content       string    `json:"content"`
	Status        string    `json:"status"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

func (r *record) encode(enc *json.Encoder) error {
	if r.UserKey != "" {
		if _, err := identifier.CompactURLV1.Parse(r.UserKey); err != nil {
			return fmt.Errorf("invalid source user key")
		}
	}
	ids := []*string{&r.ID, &r.ResourceID}
	if r.ParentID != "" {
		ids = append(ids, &r.ParentID)
	}
	for _, id := range ids {
		if _, err := identifier.Parse(*id); err != nil {
			return fmt.Errorf("invalid source identifier")
		}
		*id = gallery.PublicID(*id)
	}
	r.Site, r.ResourceType = "gallery", "image"
	r.CreatedAt, r.UpdatedAt = r.CreatedAt.UTC(), r.UpdatedAt.UTC()
	return enc.Encode(r)
}

func Export(ctx context.Context, db *sql.DB, out io.Writer) (int, error) {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, snapshot)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	enc := json.NewEncoder(out)
	n := 0
	for rows.Next() {
		var r record
		if err := rows.Scan(&r.ID, &r.ResourceID, &r.ResourceTitle, &r.ParentID, &r.UserKey, &r.AuthorName, &r.Content, &r.Status, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return 0, err
		}
		if err := r.encode(enc); err != nil {
			return 0, err
		}
		n++
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return n, nil
}
