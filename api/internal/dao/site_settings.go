package dao

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/yueli-official/gallery/api/internal/galleryerr"
	"github.com/yueli-official/gallery/api/internal/model"
)

func (p *PG) SiteSettings(ctx context.Context) (*model.SiteSettings, error) {
	var value *model.SiteSettings
	if err := p.db.Model("gallery_site_settings").Ctx(ctx).Order("site_key ASC").Limit(1).Scan(&value); err != nil {
		return nil, gerror.Wrap(err, "query gallery site settings")
	}
	if value == nil {
		return nil, nil
	}
	policy, err := p.SubmissionPolicy(ctx)
	if err != nil {
		return nil, err
	}
	value.SubmissionPolicy = policy
	if err := p.db.Model("gallery_home_sections").
		Ctx(ctx).
		Where("site_key", "gallery").
		Order("position ASC").
		Scan(&value.HomeSections); err != nil {
		return nil, gerror.Wrap(err, "query gallery home sections")
	}
	for _, section := range value.HomeSections {
		if section.Key == "random" {
			value.RandomBatchSize = section.ItemLimit
			break
		}
	}
	appearance, err := p.readAppearance(ctx)
	if err != nil {
		return nil, err
	}
	value.Appearance = appearance
	return value, nil
}

func (p *PG) SubmissionPolicy(ctx context.Context) (model.SubmissionPolicy, error) {
	var value *model.SubmissionPolicy
	err := p.db.Model("gallery_site_settings").Ctx(ctx).
		Fields("submission_mode, guest_submission_daily_limit, user_submission_daily_limit, admin_submission_daily_limit").
		Where("site_key", "gallery").Scan(&value)
	if err != nil {
		return model.SubmissionPolicy{}, err
	}
	if value == nil {
		return model.SubmissionPolicy{}, galleryerr.NotInitialized("site_settings")
	}
	return *value, nil
}

func (p *PG) SpotlightCharacters(ctx context.Context) ([]model.SpotlightCharacter, error) {
	values := make([]model.SpotlightCharacter, 0)
	if err := p.db.Model("gallery_spotlight_characters").
		Ctx(ctx).
		Where("enabled", true).
		Order("position ASC").
		Scan(&values); err != nil {
		return nil, gerror.Wrap(err, "query gallery spotlight characters")
	}
	return values, nil
}

func (p *PG) CategoryCovers(ctx context.Context) (map[string]model.CategoryCover, error) {
	rows, err := p.db.GetAll(ctx, `
SELECT c.slug AS category_slug, cc.image_url, cc.thumb_url, cc.accent
FROM gallery_category_covers cc
JOIN gallery_categories c ON c.id = cc.category_id`)
	if err != nil {
		return nil, gerror.Wrap(err, "query gallery category covers")
	}
	result := make(map[string]model.CategoryCover, len(rows))
	for _, row := range rows {
		value := model.CategoryCover{
			CategorySlug: row["category_slug"].String(),
			ImageURL:     row["image_url"].String(),
			ThumbURL:     row["thumb_url"].String(),
			Accent:       row["accent"].String(),
		}
		result[value.CategorySlug] = value
	}
	return result, nil
}

func (p *PG) HomePresentation(ctx context.Context) (*model.HomePresentation, error) {
	spotlight := make([]model.SpotlightCharacter, 0)
	if err := p.db.Model("gallery_spotlight_characters").
		Ctx(ctx).
		Order("position ASC").
		Scan(&spotlight); err != nil {
		return nil, gerror.Wrap(err, "query gallery spotlight characters")
	}
	covers := make([]model.CategoryCover, 0)
	rows, err := p.db.GetAll(ctx, `
SELECT c.slug AS category_slug, c.name AS category_name, cc.image_url, cc.thumb_url, cc.accent
FROM gallery_category_covers cc
JOIN gallery_categories c ON c.id = cc.category_id
ORDER BY c.editorial_position ASC, c.slug ASC`)
	if err != nil {
		return nil, gerror.Wrap(err, "query gallery category covers")
	}
	for _, row := range rows {
		covers = append(covers, model.CategoryCover{
			CategorySlug: row["category_slug"].String(),
			CategoryName: row["category_name"].String(),
			ImageURL:     row["image_url"].String(),
			ThumbURL:     row["thumb_url"].String(),
			Accent:       row["accent"].String(),
		})
	}
	return &model.HomePresentation{Spotlight: spotlight, Categories: covers}, nil
}

func (p *PG) ReplaceHomePresentation(ctx context.Context, input model.HomePresentationUpdateInput) error {
	return p.db.Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if _, err := tx.Exec("DELETE FROM gallery_spotlight_characters"); err != nil {
			return gerror.Wrap(err, "clear gallery spotlight characters")
		}
		for index := range input.Spotlight {
			value := input.Spotlight[index]
			position := value.Position
			if position <= 0 {
				position = index + 1
			}
			if _, err := tx.Exec(`
INSERT INTO gallery_spotlight_characters
(id, position, name, series, faction, image_url, thumb_url, accent, wash, enabled, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NOW())`,
				value.ID, position, value.Name, value.Series, value.Faction,
				value.ImageURL, value.ThumbURL, value.Accent, value.Wash, value.Enabled); err != nil {
				return gerror.Wrap(err, "replace gallery spotlight character")
			}
		}
		if _, err := tx.Exec("DELETE FROM gallery_category_covers"); err != nil {
			return gerror.Wrap(err, "clear gallery category covers")
		}
		for _, value := range input.Categories {
			result, err := tx.Exec(`
INSERT INTO gallery_category_covers (category_id, image_url, thumb_url, accent, updated_at)
SELECT id, ?, ?, ?, NOW() FROM gallery_categories WHERE slug = ?`,
				value.ImageURL, value.ThumbURL, value.Accent, value.CategorySlug)
			if err != nil {
				return gerror.Wrap(err, "replace gallery category cover")
			}
			affected, err := result.RowsAffected()
			if err != nil {
				return gerror.Wrap(err, "read gallery category cover result")
			}
			if affected == 0 {
				return galleryerr.Validation("categorySlug", "unknown category")
			}
		}
		return nil
	})
}

func (p *PG) UpdateSiteSettings(ctx context.Context, input model.SiteSettingsUpdateInput) (*model.SiteSettings, error) {
	err := p.siteReferences(ctx, input, func(ctx context.Context, tx gdb.TX) error {
		tx = tx.Ctx(ctx)
		randomBatchSize := 24
		for _, section := range input.HomeSections {
			if section.Key == "random" {
				randomBatchSize = section.ItemLimit
				break
			}
		}
		result, err := tx.Exec(`
UPDATE gallery_site_settings
SET name = ?,
    title = ?,
    description = ?,
    search_placeholder = ?,
    footer_tagline = ?,
    random_batch_size = ?,
    random_candidate_size = ?,
    updated_at = NOW()
WHERE site_key = 'gallery'`,
			input.Name,
			input.Title,
			input.Description,
			input.SearchPlaceholder,
			input.FooterTagline,
			randomBatchSize,
			input.RandomCandidateSize,
		)
		if err != nil {
			return gerror.Wrap(err, "update gallery site settings")
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return gerror.Wrap(err, "count updated gallery site settings")
		}
		if affected == 0 {
			return galleryerr.NotInitialized("site_settings")
		}
		if policy := input.SubmissionPolicy; policy != nil {
			if _, err := tx.Exec(`
UPDATE gallery_site_settings
SET submission_mode = ?, guest_submission_daily_limit = ?,
    user_submission_daily_limit = ?, admin_submission_daily_limit = ?
WHERE site_key = 'gallery'`, policy.Mode, policy.GuestDailyLimit, policy.UserDailyLimit, policy.AdminDailyLimit); err != nil {
				return err
			}
		}
		if input.Appearance != nil {
			if err := writeAppearance(ctx, tx, *input.Appearance); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`
UPDATE gallery_home_sections
SET position = position + 10
WHERE site_key = 'gallery'`); err != nil {
			return gerror.Wrap(err, "prepare gallery home section reorder")
		}
		for _, section := range input.HomeSections {
			result, err := tx.Exec(`
UPDATE gallery_home_sections
SET enabled = ?,
    position = ?,
    title = ?,
    action_label = ?,
    item_limit = ?,
    updated_at = NOW()
WHERE site_key = 'gallery' AND section_key = ?`,
				section.Enabled,
				section.Position,
				section.Title,
				section.ActionLabel,
				section.ItemLimit,
				section.Key,
			)
			if err != nil {
				return gerror.Wrap(err, "update gallery home section")
			}
			affected, err := result.RowsAffected()
			if err != nil {
				return gerror.Wrap(err, "count updated gallery home section")
			}
			if affected == 0 {
				return galleryerr.NotInitialized("home_section_" + section.Key)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return p.SiteSettings(ctx)
}
