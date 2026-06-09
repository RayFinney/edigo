package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	appdelivery "github.com/sunzinet/edigo/internal/app/delivery"
	"github.com/sunzinet/edigo/internal/domain/story"
)

func unmarshalInto(b []byte, dst *map[string]any) error {
	if len(b) == 0 {
		return nil
	}
	if err := json.Unmarshal(b, dst); err != nil {
		return fmt.Errorf("postgres: decode content: %w", err)
	}
	return nil
}

// DeliveryRepo serves the read-side queries. Every query filters
// deleted_at IS NULL and excludes folders.
type DeliveryRepo struct {
	tm *TxManager
}

func NewDeliveryRepo(tm *TxManager) *DeliveryRepo { return &DeliveryRepo{tm: tm} }

const deliveryColumns = `s.id, s.uuid, s.space_id, s.name, s.slug, s.full_slug, s.parent_id,
	s.is_folder, s.content_type_id, s.position, s.content, s.published_content, s.published_at,
	s.created_at, s.updated_at, ct.slug`

func (r *DeliveryRepo) GetBySlug(ctx context.Context, spaceID, fullSlug string) (story.Story, string, error) {
	row := r.tm.DB(ctx).QueryRow(ctx, `
		SELECT `+deliveryColumns+`
		FROM stories s
		JOIN content_types ct ON ct.id = s.content_type_id AND ct.space_id = s.space_id
		WHERE s.space_id = $1 AND s.full_slug = $2
		  AND s.deleted_at IS NULL AND s.is_folder = false`, spaceID, fullSlug)
	return scanDeliveryStory(row)
}

func (r *DeliveryRepo) List(ctx context.Context, q appdelivery.ListQuery, publishedOnly bool) ([]story.Story, []string, int, error) {
	where := `s.space_id = $1 AND s.deleted_at IS NULL AND s.is_folder = false`
	args := []any{q.SpaceID}
	if publishedOnly {
		where += ` AND s.published_at IS NOT NULL`
	}
	if q.StartsWith != "" {
		args = append(args, escapeLike(q.StartsWith)+"%")
		where += fmt.Sprintf(` AND s.full_slug LIKE $%d`, len(args))
	}
	if q.ContentTypeSlug != "" {
		args = append(args, q.ContentTypeSlug)
		where += fmt.Sprintf(` AND ct.slug = $%d`, len(args))
	}
	from := ` FROM stories s
		JOIN content_types ct ON ct.id = s.content_type_id AND ct.space_id = s.space_id
		WHERE ` + where

	var total int
	if err := r.tm.DB(ctx).QueryRow(ctx, `SELECT count(*)`+from, args...).Scan(&total); err != nil {
		return nil, nil, 0, mapError(err)
	}
	args = append(args, q.PerPage, (q.Page-1)*q.PerPage)
	rows, err := r.tm.DB(ctx).Query(ctx, `
		SELECT `+deliveryColumns+from+`
		ORDER BY s.full_slug
		LIMIT $`+fmt.Sprint(len(args)-1)+` OFFSET $`+fmt.Sprint(len(args)), args...)
	if err != nil {
		return nil, nil, 0, mapError(err)
	}
	defer rows.Close()
	var stories []story.Story
	var ctSlugs []string
	for rows.Next() {
		st, slug, err := scanDeliveryStory(rows)
		if err != nil {
			return nil, nil, 0, err
		}
		stories = append(stories, st)
		ctSlugs = append(ctSlugs, slug)
	}
	return stories, ctSlugs, total, rows.Err()
}

func scanDeliveryStory(row interface{ Scan(...any) error }) (story.Story, string, error) {
	var s story.Story
	var ctSlug string
	var content, published []byte
	if err := row.Scan(&s.ID, &s.UUID, &s.SpaceID, &s.Name, &s.Slug, &s.FullSlug, &s.ParentID,
		&s.IsFolder, &s.ContentTypeID, &s.Position, &content, &published, &s.PublishedAt,
		&s.CreatedAt, &s.UpdatedAt, &ctSlug); err != nil {
		return story.Story{}, "", mapError(err)
	}
	if err := unmarshalInto(content, &s.Content); err != nil {
		return story.Story{}, "", err
	}
	if err := unmarshalInto(published, &s.PublishedContent); err != nil {
		return story.Story{}, "", err
	}
	return s, ctSlug, nil
}

// escapeLike neutralizes LIKE metacharacters in user input (slugs cannot
// contain them, but the parameter is request-derived — defense in depth).
func escapeLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	return strings.ReplaceAll(s, `_`, `\_`)
}
