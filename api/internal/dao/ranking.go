package dao

import (
	"context"
	"errors"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/yueli-official/gallery/api/internal/model"
)

func (p *PG) Ranking(ctx context.Context, kind, window string, limit int) (*model.Ranking, error) {
	cutoff := time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC)
	now := time.Now().UTC()
	switch window {
	case "24h":
		cutoff = now.Add(-24 * time.Hour)
	case "7d":
		cutoff = now.AddDate(0, 0, -7)
	case "30d":
		cutoff = now.AddDate(0, 0, -30)
	}
	snapshot, err := p.currentRankingSnapshot(ctx, kind, window)
	if err != nil {
		return nil, err
	}
	if snapshot == nil {
		snapshot, err = p.refreshRankingSnapshot(ctx, kind, window, cutoff, max(limit, 60))
		if err != nil {
			// A snapshot refresh is an optimization boundary. If the writer is
			// temporarily unavailable, serve the latest materialized result instead
			// of turning the public ranking page into a hard failure.
			stale, staleErr := p.latestRankingSnapshot(ctx, kind, window)
			if staleErr != nil || stale == nil {
				return nil, err
			}
			snapshot = stale
		}
	}
	query := imageCardSelect + `
JOIN gallery_ranking_entries ranking_entry ON ranking_entry.image_id = i.id
WHERE ranking_entry.snapshot_id = ?::uuid AND ` + eligibleImage + `
ORDER BY ranking_entry.rank
LIMIT ?`
	values, err := p.cards(ctx, query, snapshot.ID, limit)
	if err != nil {
		return nil, err
	}
	return &model.Ranking{Kind: kind, Window: window, Generated: gtime.NewFromTime(snapshot.GeneratedAt), Images: values}, nil
}

func (p *PG) latestRankingSnapshot(ctx context.Context, kind, window string) (*rankingSnapshot, error) {
	var rows []rankingSnapshot
	if err := p.db.Ctx(ctx).Raw(`
SELECT id::text AS id, generated_at
FROM gallery_ranking_snapshots
WHERE ranking_kind = ? AND window_key = ?
ORDER BY generated_at DESC
LIMIT 1`, kind, window).Scan(&rows); err != nil {
		return nil, gerror.Wrap(err, "query latest gallery ranking snapshot")
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

type rankingSnapshot struct {
	ID          string    `orm:"id"`
	GeneratedAt time.Time `orm:"generated_at"`
}

func (p *PG) currentRankingSnapshot(ctx context.Context, kind, window string) (*rankingSnapshot, error) {
	var rows []rankingSnapshot
	if err := p.db.Ctx(ctx).Raw(`
SELECT id::text AS id, generated_at
FROM gallery_ranking_snapshots
WHERE ranking_kind = ? AND window_key = ? AND expires_at > NOW()
ORDER BY generated_at DESC
LIMIT 1`, kind, window).Scan(&rows); err != nil {
		return nil, gerror.Wrap(err, "query current gallery ranking snapshot")
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

func (p *PG) refreshRankingSnapshot(ctx context.Context, kind, window string, cutoff time.Time, limit int) (*rankingSnapshot, error) {
	score := map[string]string{
		"trending":       "COALESCE(SUM(metric.qualified_views), 0) + COALESCE(SUM(metric.favorites), 0) * 4",
		"most_viewed":    "COALESCE(SUM(metric.qualified_views), 0)",
		"most_favorited": "COALESCE(SUM(metric.favorites), 0)",
	}[kind]
	var snapshot *rankingSnapshot
	err := p.db.Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		tx = tx.Ctx(ctx)
		if _, err := tx.Ctx(ctx).Exec(`SELECT pg_advisory_xact_lock(hashtextextended(?::text, 0))`, "gallery-ranking:"+kind+":"+window); err != nil {
			return gerror.Wrap(err, "lock gallery ranking refresh")
		}
		var existing []rankingSnapshot
		if err := tx.Raw(`
SELECT id::text AS id, generated_at
FROM gallery_ranking_snapshots
WHERE ranking_kind = ? AND window_key = ? AND expires_at > NOW()
ORDER BY generated_at DESC
LIMIT 1`, kind, window).Scan(&existing); err != nil {
			return gerror.Wrap(err, "recheck gallery ranking snapshot")
		}
		if len(existing) != 0 {
			snapshot = &existing[0]
			return nil
		}
		var created []rankingSnapshot
		if err := tx.Raw(`
INSERT INTO gallery_ranking_snapshots (id, ranking_kind, window_key, generated_at, expires_at)
VALUES (?::uuid, ?, ?, NOW(), NOW() + INTERVAL '5 minutes')
RETURNING id::text AS id, generated_at`, newIdentifier(), kind, window).Scan(&created); err != nil {
			return gerror.Wrap(err, "create gallery ranking snapshot")
		}
		if len(created) != 1 {
			return errors.New("gallery ranking snapshot insert returned no row")
		}
		snapshot = &created[0]
		query := `
WITH scores AS (
    SELECT i.id, i.published_at,
           (` + score + `)::double precision AS score
    FROM gallery_images i
    LEFT JOIN gallery_image_metrics_daily metric
      ON metric.image_id = i.id AND metric.metric_date >= ?::date
    WHERE ` + eligibleImage + `
    GROUP BY i.id, i.published_at
), ranked AS (
    SELECT id, score,
           ROW_NUMBER() OVER (ORDER BY score DESC, published_at DESC, id DESC) AS rank
    FROM scores
)
INSERT INTO gallery_ranking_entries (snapshot_id, image_id, rank, score)
SELECT ?::uuid, id, rank, score
FROM ranked
WHERE rank <= ?`
		if _, err := tx.Ctx(ctx).Exec(query, cutoff, snapshot.ID, limit); err != nil {
			return gerror.Wrap(err, "populate gallery ranking snapshot")
		}
		if _, err := tx.Ctx(ctx).Exec(`DELETE FROM gallery_ranking_snapshots WHERE expires_at < NOW() - INTERVAL '1 day'`); err != nil {
			return gerror.Wrap(err, "prune gallery ranking snapshots")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return snapshot, nil
}
