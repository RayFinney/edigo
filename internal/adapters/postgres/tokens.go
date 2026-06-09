package postgres

import (
	"context"

	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/token"
)

type TokenRepo struct {
	tm *TxManager
}

func NewTokenRepo(tm *TxManager) *TokenRepo { return &TokenRepo{tm: tm} }

func (r *TokenRepo) Insert(ctx context.Context, t token.APIToken) error {
	_, err := r.tm.DB(ctx).Exec(ctx, `
		INSERT INTO api_tokens (id, space_id, name, token_hash, grade, published_only, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		t.ID, t.SpaceID, t.Name, t.Hash, string(t.Grade), t.PublishedOnly, t.CreatedAt)
	return mapError(err)
}

func (r *TokenRepo) Delete(ctx context.Context, spaceID, id string) error {
	tag, err := r.tm.DB(ctx).Exec(ctx,
		`DELETE FROM api_tokens WHERE id = $1 AND space_id = $2`, id, spaceID)
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *TokenRepo) List(ctx context.Context, spaceID string) ([]token.APIToken, error) {
	rows, err := r.tm.DB(ctx).Query(ctx, `
		SELECT id, space_id, name, grade, published_only, created_at
		FROM api_tokens WHERE space_id = $1 ORDER BY created_at`, spaceID)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	var out []token.APIToken
	for rows.Next() {
		var t token.APIToken
		var grade string
		if err := rows.Scan(&t.ID, &t.SpaceID, &t.Name, &grade, &t.PublishedOnly, &t.CreatedAt); err != nil {
			return nil, mapError(err)
		}
		t.Grade = token.Grade(grade)
		out = append(out, t)
	}
	return out, rows.Err()
}

// FindByHash backs the auth service. The hash is the lookup key; raw token
// values never reach this layer.
func (r *TokenRepo) FindByHash(ctx context.Context, hash string) (token.APIToken, error) {
	var t token.APIToken
	var grade string
	err := r.tm.DB(ctx).QueryRow(ctx, `
		SELECT id, space_id, name, grade, published_only, created_at
		FROM api_tokens WHERE token_hash = $1`, hash).
		Scan(&t.ID, &t.SpaceID, &t.Name, &grade, &t.PublishedOnly, &t.CreatedAt)
	if err != nil {
		return token.APIToken{}, mapError(err)
	}
	t.Grade = token.Grade(grade)
	return t, nil
}
