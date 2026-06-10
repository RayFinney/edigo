package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/story"
)

// Version persistence lives on StoryRepo: it implements both app/story.Repo
// and app/story.VersionRepo.

func (r *StoryRepo) SetPublished(ctx context.Context, s story.Story) error {
	content, err := marshalContent(s.PublishedContent)
	if err != nil {
		return err
	}
	tag, err := r.tm.DB(ctx).Exec(ctx, `
		UPDATE stories SET published_content = $3, published_at = $4, updated_at = $5
		WHERE id = $1 AND space_id = $2 AND deleted_at IS NULL`,
		s.ID, s.SpaceID, content, s.PublishedAt, s.UpdatedAt)
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *StoryRepo) AppendVersion(ctx context.Context, v story.Version) error {
	content, err := marshalContent(v.Content)
	if err != nil {
		return err
	}
	if content == nil {
		content = []byte(`{}`)
	}
	_, err = r.tm.DB(ctx).Exec(ctx, `
		INSERT INTO story_versions (id, story_id, space_id, action, content, created_by, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		v.ID, v.StoryID, v.SpaceID, v.Action, content, v.CreatedBy, v.CreatedAt)
	return mapError(err)
}

// ListVersions intentionally omits content snapshots (fetch one via
// GetVersion); newest first.
func (r *StoryRepo) ListVersions(ctx context.Context, spaceID, storyID string, page, perPage int) ([]story.Version, int, error) {
	var total int
	if err := r.tm.DB(ctx).QueryRow(ctx,
		`SELECT count(*) FROM story_versions WHERE space_id = $1 AND story_id = $2`,
		spaceID, storyID).Scan(&total); err != nil {
		return nil, 0, mapError(err)
	}
	rows, err := r.tm.DB(ctx).Query(ctx, `
		SELECT id, story_id, space_id, action, created_by, created_at
		FROM story_versions WHERE space_id = $1 AND story_id = $2
		ORDER BY created_at DESC, id DESC
		LIMIT $3 OFFSET $4`, spaceID, storyID, perPage, (page-1)*perPage)
	if err != nil {
		return nil, 0, mapError(err)
	}
	defer rows.Close()
	var out []story.Version
	for rows.Next() {
		var v story.Version
		if err := rows.Scan(&v.ID, &v.StoryID, &v.SpaceID, &v.Action, &v.CreatedBy, &v.CreatedAt); err != nil {
			return nil, 0, mapError(err)
		}
		out = append(out, v)
	}
	return out, total, rows.Err()
}

func (r *StoryRepo) GetVersion(ctx context.Context, spaceID, storyID, versionID string) (story.Version, error) {
	var v story.Version
	var content []byte
	err := r.tm.DB(ctx).QueryRow(ctx, `
		SELECT id, story_id, space_id, action, content, created_by, created_at
		FROM story_versions WHERE id = $1 AND space_id = $2 AND story_id = $3`,
		versionID, spaceID, storyID).
		Scan(&v.ID, &v.StoryID, &v.SpaceID, &v.Action, &content, &v.CreatedBy, &v.CreatedAt)
	if err != nil {
		return story.Version{}, mapError(err)
	}
	if len(content) > 0 {
		if err := json.Unmarshal(content, &v.Content); err != nil {
			return story.Version{}, fmt.Errorf("postgres: decode version content: %w", err)
		}
	}
	return v, nil
}
