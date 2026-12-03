package dao

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/yueli-official/asset/referencesync"
	"github.com/yueli-official/foundation/go/webhook"
	"github.com/yueli-official/foundation/go/work"
	workpostgres "github.com/yueli-official/foundation/go/work/postgres"
	"github.com/yueli-official/gallery/api/internal/galleryerr"
	"github.com/yueli-official/gallery/api/internal/gallerywebhook"
	"github.com/yueli-official/gallery/api/internal/model"
)

type PG struct {
	references   *referencesync.Module
	mediaOrigins []string
	db           gdb.DB
	work         *workpostgres.Adapter
	webhooks     TransactionalWebhookPublisher
}

type TransactionalWebhookPublisher interface {
	PublishTx(context.Context, *sql.Tx, webhook.EventCommand) (webhook.EventReceipt, error)
}

func (p *PG) SetWebhook(runtime TransactionalWebhookPublisher) {
	p.webhooks = runtime
}

func NewPG(db gdb.DB, adapters ...*workpostgres.Adapter) *PG {
	var adapter *workpostgres.Adapter
	if len(adapters) > 0 {
		adapter = adapters[0]
	}
	return &PG{db: db, work: adapter}
}

func (p *PG) enqueueClassificationRefresh(
	ctx context.Context,
	tx gdb.TX,
	catalogID string,
	revision uint64,
	eventType string,
	payload json.RawMessage,
) error {
	if p.work == nil {
		if _, err := tx.Ctx(ctx).Exec(`
INSERT INTO gallery_classification_outbox (event_id, catalog_id, revision, event_type, payload)
VALUES (?::uuid, ?::uuid, ?, ?, ?::jsonb)`, newIdentifier(), catalogID, revision, eventType, string(payload)); err != nil {
			return err
		}
	} else {
		envelope, err := json.Marshal(map[string]any{
			"catalogId": catalogID, "revision": revision, "eventType": eventType, "data": json.RawMessage(payload),
		})
		if err != nil {
			return err
		}
		if _, err = p.work.EnqueueTx(ctx, tx.GetSqlTX(), work.Request{
			Kind: "gallery.classification-refresh", Payload: envelope,
			IdempotencyKey: fmt.Sprintf("gallery.classification:%s:%d", catalogID, revision),
		}); err != nil {
			return err
		}
	}
	if p.webhooks == nil {
		return nil
	}
	event, err := json.Marshal(map[string]any{
		"catalogId": catalogID, "revision": revision,
		"changeType": eventType,
	})
	if err != nil {
		return err
	}
	_, err = p.webhooks.PublishTx(ctx, tx.GetSqlTX(), webhook.EventCommand{
		Type: gallerywebhook.ClassificationRevised, Subject: "classification/" + catalogID,
		Data: event, OccurredAt: time.Now().UTC(),
		IdempotencyKey: fmt.Sprintf("gallery:classification:%s:%d", catalogID, revision),
	})
	return err
}

func (p *PG) RecordEvent(ctx context.Context, subject model.Subject, imageID string, input model.EventInput) error {
	now := time.Now().UTC()
	metricDate := now.Format(time.DateOnly)
	dayStart, dayEnd := now.Truncate(24*time.Hour), now.Truncate(24*time.Hour).Add(24*time.Hour)
	subjectKey := strings.TrimSpace(subject.ID)
	if kind := strings.TrimSpace(subject.Kind); kind != "" {
		subjectKey = kind + ":" + subjectKey
	}
	identity := subjectKey
	if input.SessionKey != "" {
		identity = "session:" + input.SessionKey
	}
	return p.db.Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		tx = tx.Ctx(ctx)
		uniqueVisitor := int64(0)
		if input.Type == "qualified_view" && identity != "" {
			if _, err := tx.Ctx(ctx).Exec(`SELECT pg_advisory_xact_lock(hashtextextended(?::text, 0))`, "gallery-visitor:"+metricDate+":"+imageID+":"+identity); err != nil {
				return gerror.Wrap(err, "lock gallery daily visitor")
			}
			seen, err := tx.GetValue(`
SELECT EXISTS (
    SELECT 1
    FROM gallery_image_events
    WHERE image_id = ?::uuid
      AND event_type = 'qualified_view'
      AND occurred_at >= ?::timestamptz
      AND occurred_at < ?::timestamptz
      AND subject_key = ?
      AND session_key = ?
)`, imageID, dayStart, dayEnd, subjectKey, input.SessionKey)
			if err != nil {
				return gerror.Wrap(err, "query gallery daily visitor")
			}
			if !seen.Bool() {
				uniqueVisitor = 1
			}
		}
		result, err := tx.Ctx(ctx).Exec(`
INSERT INTO gallery_image_events (id, image_id, subject_key, session_key, event_type)
SELECT ?::uuid, i.id, ?, ?, ? FROM gallery_images i WHERE i.id = ?::uuid AND `+eligibleImage,
			newIdentifier(), subjectKey, input.SessionKey, input.Type, imageID)
		if err != nil {
			return gerror.Wrap(err, "record gallery image event")
		}
		rows, err := result.RowsAffected()
		if err != nil {
			return gerror.Wrap(err, "read gallery event result")
		}
		if rows == 0 {
			return galleryerr.NotFound("image", imageID)
		}
		delta := map[string][6]int64{
			"grid_exposure":  {1, 0, 0, 0, 0, 0},
			"qualified_view": {0, 1, uniqueVisitor, 0, 0, 0},
			"favorite":       {0, 0, 0, 1, 0, 0},
			"unfavorite":     {0, 0, 0, -1, 0, 0},
			"share":          {0, 0, 0, 0, 1, 0},
			"report":         {0, 0, 0, 0, 0, 1},
		}[input.Type]
		if _, err := tx.Ctx(ctx).Exec(`
INSERT INTO gallery_image_metrics_daily (
    image_id, metric_date, exposures, qualified_views, unique_visitors, favorites, shares, reports
)
VALUES (?::uuid, ?::date, ?, ?, ?, ?, ?, ?)
ON CONFLICT (image_id, metric_date) DO UPDATE SET
    exposures = gallery_image_metrics_daily.exposures + EXCLUDED.exposures,
    qualified_views = gallery_image_metrics_daily.qualified_views + EXCLUDED.qualified_views,
    unique_visitors = gallery_image_metrics_daily.unique_visitors + EXCLUDED.unique_visitors,
    favorites = GREATEST(0, gallery_image_metrics_daily.favorites + EXCLUDED.favorites),
    shares = gallery_image_metrics_daily.shares + EXCLUDED.shares,
    reports = gallery_image_metrics_daily.reports + EXCLUDED.reports`,
			imageID, metricDate, delta[0], delta[1], delta[2], delta[3], delta[4], delta[5]); err != nil {
			return gerror.Wrap(err, "aggregate gallery daily metric")
		}
		return nil
	})
}

func (p *PG) cards(ctx context.Context, query string, args ...any) ([]model.ImageCard, error) {
	var values []model.ImageCard
	if err := p.db.Ctx(ctx).Raw(query, args...).Scan(&values); err != nil {
		return nil, gerror.Wrap(err, "query gallery image cards")
	}
	return values, nil
}

func recordAs[T any](record gdb.Record) (*T, error) {
	if len(record) == 0 {
		return nil, nil
	}
	var value T
	if err := record.Struct(&value); err != nil {
		return nil, gerror.Wrap(err, fmt.Sprintf("map %T database record", value))
	}
	return &value, nil
}

func oneOf(value string, choices ...string) bool {
	for _, choice := range choices {
		if value == choice {
			return true
		}
	}
	return false
}
