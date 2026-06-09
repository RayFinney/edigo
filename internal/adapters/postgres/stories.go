package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	appstory "github.com/sunzinet/edigo/internal/app/story"
	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/story"
)

type StoryRepo struct {
	tm *TxManager
}

func NewStoryRepo(tm *TxManager) *StoryRepo { return &StoryRepo{tm: tm} }

func marshalContent(c map[string]any) ([]byte, error) {
	if c == nil {
		return nil, nil
	}
	return json.Marshal(c)
}

func (r *StoryRepo) Insert(ctx context.Context, s story.Story) error {
	content, err := marshalContent(s.Content)
	if err != nil {
		return err
	}
	_, err = r.tm.DB(ctx).Exec(ctx, `
		INSERT INTO stories (id, uuid, space_id, name, slug, full_slug, parent_id,
		                     is_folder, content_type_id, position, content, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`,
		s.ID, s.UUID, s.SpaceID, s.Name, s.Slug, s.FullSlug, s.ParentID,
		s.IsFolder, s.ContentTypeID, s.Position, content, s.CreatedAt, s.UpdatedAt)
	return mapError(err)
}

func (r *StoryRepo) Update(ctx context.Context, s story.Story) error {
	content, err := marshalContent(s.Content)
	if err != nil {
		return err
	}
	tag, err := r.tm.DB(ctx).Exec(ctx, `
		UPDATE stories SET name = $3, content = $4, updated_at = $5
		WHERE id = $1 AND space_id = $2 AND deleted_at IS NULL`,
		s.ID, s.SpaceID, s.Name, content, s.UpdatedAt)
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *StoryRepo) UpdateTree(ctx context.Context, s story.Story) error {
	tag, err := r.tm.DB(ctx).Exec(ctx, `
		UPDATE stories SET parent_id = $3, position = $4, full_slug = $5, updated_at = $6
		WHERE id = $1 AND space_id = $2 AND deleted_at IS NULL`,
		s.ID, s.SpaceID, s.ParentID, s.Position, s.FullSlug, s.UpdatedAt)
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// RecomputeDescendantSlugs rebuilds full_slug for the whole subtree below
// the given node from parent-child links. The space filter appears in both
// the anchor and the recursive member (T6): a move in one space can never
// touch rows of another.
func (r *StoryRepo) RecomputeDescendantSlugs(ctx context.Context, spaceID, id string) error {
	_, err := r.tm.DB(ctx).Exec(ctx, `
		WITH RECURSIVE subtree AS (
			SELECT id, full_slug FROM stories
			WHERE id = $1 AND space_id = $2
			UNION ALL
			SELECT s.id, subtree.full_slug || '/' || s.slug
			FROM stories s
			JOIN subtree ON s.parent_id = subtree.id
			WHERE s.space_id = $2
		)
		UPDATE stories st
		SET full_slug = subtree.full_slug
		FROM subtree
		WHERE st.id = subtree.id AND st.space_id = $2 AND st.id <> $1`,
		id, spaceID)
	return mapError(err)
}

func (r *StoryRepo) SoftDelete(ctx context.Context, s story.Story) error {
	tag, err := r.tm.DB(ctx).Exec(ctx, `
		UPDATE stories SET deleted_at = $3
		WHERE id = $1 AND space_id = $2 AND deleted_at IS NULL`,
		s.ID, s.SpaceID, s.DeletedAt)
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

const storyColumns = `id, uuid, space_id, name, slug, full_slug, parent_id,
	is_folder, content_type_id, position, content, published_content, published_at,
	created_at, updated_at`

func scanStory(row interface{ Scan(...any) error }) (story.Story, error) {
	var s story.Story
	var content, published []byte
	if err := row.Scan(&s.ID, &s.UUID, &s.SpaceID, &s.Name, &s.Slug, &s.FullSlug, &s.ParentID,
		&s.IsFolder, &s.ContentTypeID, &s.Position, &content, &published, &s.PublishedAt,
		&s.CreatedAt, &s.UpdatedAt); err != nil {
		return story.Story{}, mapError(err)
	}
	if len(content) > 0 {
		if err := json.Unmarshal(content, &s.Content); err != nil {
			return story.Story{}, fmt.Errorf("postgres: decode story content: %w", err)
		}
	}
	if len(published) > 0 {
		if err := json.Unmarshal(published, &s.PublishedContent); err != nil {
			return story.Story{}, fmt.Errorf("postgres: decode published content: %w", err)
		}
	}
	return s, nil
}

func (r *StoryRepo) Get(ctx context.Context, spaceID, id string) (story.Story, error) {
	row := r.tm.DB(ctx).QueryRow(ctx, `
		SELECT `+storyColumns+` FROM stories
		WHERE id = $1 AND space_id = $2 AND deleted_at IS NULL`, id, spaceID)
	return scanStory(row)
}

func (r *StoryRepo) List(ctx context.Context, q appstory.ListQuery) ([]story.Story, int, error) {
	where := `space_id = $1 AND deleted_at IS NULL`
	args := []any{q.SpaceID}
	if q.RootsOnly {
		where += ` AND parent_id IS NULL`
	} else if q.ParentID != nil {
		args = append(args, *q.ParentID)
		where += fmt.Sprintf(` AND parent_id = $%d`, len(args))
	}
	if q.ContentTypeID != "" {
		args = append(args, q.ContentTypeID)
		where += fmt.Sprintf(` AND content_type_id = $%d`, len(args))
	}

	var total int
	if err := r.tm.DB(ctx).QueryRow(ctx, `SELECT count(*) FROM stories WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, mapError(err)
	}

	args = append(args, q.PerPage, (q.Page-1)*q.PerPage)
	rows, err := r.tm.DB(ctx).Query(ctx, `
		SELECT `+storyColumns+` FROM stories WHERE `+where+`
		ORDER BY is_folder DESC, position, full_slug
		LIMIT $`+fmt.Sprint(len(args)-1)+` OFFSET $`+fmt.Sprint(len(args)), args...)
	if err != nil {
		return nil, 0, mapError(err)
	}
	defer rows.Close()
	var out []story.Story
	for rows.Next() {
		s, err := scanStory(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, s)
	}
	return out, total, rows.Err()
}

func (r *StoryRepo) CountChildren(ctx context.Context, spaceID, id string) (int, error) {
	var n int
	err := r.tm.DB(ctx).QueryRow(ctx, `
		SELECT count(*) FROM stories
		WHERE space_id = $1 AND parent_id = $2 AND deleted_at IS NULL`, spaceID, id).Scan(&n)
	if err != nil {
		return 0, mapError(err)
	}
	return n, nil
}
