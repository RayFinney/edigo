package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/space"
)

// previewTargetsJSON marshals the targets for the JSONB column; reads are
// defensive — malformed stored JSON maps to an error, never a panic (V13).
func previewTargetsJSON(targets []space.PreviewTarget) ([]byte, error) {
	if targets == nil {
		targets = []space.PreviewTarget{}
	}
	return json.Marshal(targets)
}

func scanPreviewTargets(raw []byte, dst *[]space.PreviewTarget) error {
	if len(raw) == 0 {
		*dst = nil
		return nil
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("preview_targets: %w", err)
	}
	return nil
}

type SpaceRepo struct {
	tm *TxManager
}

func NewSpaceRepo(tm *TxManager) *SpaceRepo { return &SpaceRepo{tm: tm} }

func (r *SpaceRepo) Insert(ctx context.Context, s space.Space) error {
	targets, err := previewTargetsJSON(s.PreviewTargets)
	if err != nil {
		return err
	}
	_, err = r.tm.DB(ctx).Exec(ctx, `
		INSERT INTO spaces (id, name, slug, default_language, languages, preview_targets, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		s.ID, s.Name, s.Slug, s.DefaultLanguage, s.Languages, targets, s.CreatedAt, s.UpdatedAt)
	return mapError(err)
}

func (r *SpaceRepo) Update(ctx context.Context, s space.Space) error {
	targets, err := previewTargetsJSON(s.PreviewTargets)
	if err != nil {
		return err
	}
	tag, err := r.tm.DB(ctx).Exec(ctx, `
		UPDATE spaces SET name = $2, default_language = $3, languages = $4, preview_targets = $5, updated_at = $6
		WHERE id = $1`,
		s.ID, s.Name, s.DefaultLanguage, s.Languages, targets, s.UpdatedAt)
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *SpaceRepo) Delete(ctx context.Context, id string) error {
	// memberships, roles, webhooks, remote hooks go first (RESTRICT FKs);
	// same tx as the caller. Deliveries cascade off subscriptions.
	for _, q := range []string{
		`DELETE FROM memberships WHERE space_id = $1`,
		`DELETE FROM roles WHERE space_id = $1`,
		`DELETE FROM webhook_subscriptions WHERE space_id = $1`,
		`DELETE FROM remote_hooks WHERE space_id = $1`,
	} {
		if _, err := r.tm.DB(ctx).Exec(ctx, q, id); err != nil {
			return mapError(err)
		}
	}
	tag, err := r.tm.DB(ctx).Exec(ctx, `DELETE FROM spaces WHERE id = $1`, id)
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *SpaceRepo) Get(ctx context.Context, id string) (space.Space, error) {
	var (
		s   space.Space
		raw []byte
	)
	err := r.tm.DB(ctx).QueryRow(ctx, `
		SELECT id, name, slug, default_language, languages, preview_targets, created_at, updated_at
		FROM spaces WHERE id = $1`, id).
		Scan(&s.ID, &s.Name, &s.Slug, &s.DefaultLanguage, &s.Languages, &raw, &s.CreatedAt, &s.UpdatedAt)
	if err != nil {
		return space.Space{}, mapError(err)
	}
	if err := scanPreviewTargets(raw, &s.PreviewTargets); err != nil {
		return space.Space{}, err
	}
	return s, nil
}

func (r *SpaceRepo) List(ctx context.Context) ([]space.Space, error) {
	rows, err := r.tm.DB(ctx).Query(ctx, `
		SELECT id, name, slug, default_language, languages, preview_targets, created_at, updated_at
		FROM spaces ORDER BY created_at`)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	var out []space.Space
	for rows.Next() {
		var (
			s   space.Space
			raw []byte
		)
		if err := rows.Scan(&s.ID, &s.Name, &s.Slug, &s.DefaultLanguage, &s.Languages, &raw, &s.CreatedAt, &s.UpdatedAt); err != nil {
			return nil, mapError(err)
		}
		if err := scanPreviewTargets(raw, &s.PreviewTargets); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// ListForUser returns the spaces the user is a member of (S18: INNER JOIN —
// no membership row, no space).
func (r *SpaceRepo) ListForUser(ctx context.Context, userID string) ([]space.Space, error) {
	rows, err := r.tm.DB(ctx).Query(ctx, `
		SELECT s.id, s.name, s.slug, s.default_language, s.languages, s.preview_targets, s.created_at, s.updated_at
		FROM spaces s
		JOIN memberships m ON m.space_id = s.id
		WHERE m.user_id = $1
		ORDER BY s.name`, userID)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	var out []space.Space
	for rows.Next() {
		var (
			s   space.Space
			raw []byte
		)
		if err := rows.Scan(&s.ID, &s.Name, &s.Slug, &s.DefaultLanguage, &s.Languages, &raw, &s.CreatedAt, &s.UpdatedAt); err != nil {
			return nil, mapError(err)
		}
		if err := scanPreviewTargets(raw, &s.PreviewTargets); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// CountContent reports content types + stories in the space. The content
// tables land in tasks 03/04; the queries are written against them already
// so space deletion is guarded from the moment they exist.
func (r *SpaceRepo) CountContent(ctx context.Context, id string) (int, error) {
	var n int
	err := r.tm.DB(ctx).QueryRow(ctx, `
		SELECT (SELECT count(*) FROM content_types WHERE space_id = $1)
		     + (SELECT count(*) FROM stories WHERE space_id = $1)`, id).Scan(&n)
	if err != nil {
		return 0, mapError(err)
	}
	return n, nil
}

// Exists implements the token service's SpaceChecker.
func (r *SpaceRepo) Exists(ctx context.Context, id string) error {
	var one int
	err := r.tm.DB(ctx).QueryRow(ctx, `SELECT 1 FROM spaces WHERE id = $1`, id).Scan(&one)
	return mapError(err)
}
