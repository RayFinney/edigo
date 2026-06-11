package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	appasset "github.com/sunzinet/edigo/internal/app/asset"
	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/asset"
)

type AssetRepo struct {
	tm *TxManager
}

func NewAssetRepo(tm *TxManager) *AssetRepo { return &AssetRepo{tm: tm} }

func (r *AssetRepo) Insert(ctx context.Context, a asset.Asset) error {
	alt, err := json.Marshal(a.Alt)
	if err != nil {
		return err
	}
	_, err = r.tm.DB(ctx).Exec(ctx, `
		INSERT INTO assets (id, space_id, folder_id, filename, content_type, size_bytes,
		                    width, height, alt, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		a.ID, a.SpaceID, a.FolderID, a.Filename, a.ContentType, a.SizeBytes,
		a.Width, a.Height, alt, a.CreatedAt, a.UpdatedAt)
	return mapError(err)
}

// GetMany returns the live assets among ids, keyed by id (delivery's
// asset-field resolution; missing/deleted ids are simply absent).
func (r *AssetRepo) GetMany(ctx context.Context, spaceID string, ids []string) (map[string]asset.Asset, error) {
	if len(ids) == 0 {
		return map[string]asset.Asset{}, nil
	}
	rows, err := r.tm.DB(ctx).Query(ctx, `
		SELECT `+assetColumns+` FROM assets
		WHERE space_id = $1 AND id = ANY($2) AND deleted_at IS NULL`, spaceID, ids)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	out := make(map[string]asset.Asset, len(ids))
	for rows.Next() {
		a, err := scanAsset(rows)
		if err != nil {
			return nil, mapError(err)
		}
		out[a.ID] = a
	}
	return out, rows.Err()
}

func (r *AssetRepo) Update(ctx context.Context, a asset.Asset) error {
	alt, err := json.Marshal(a.Alt)
	if err != nil {
		return err
	}
	tag, err := r.tm.DB(ctx).Exec(ctx, `
		UPDATE assets SET filename = $3, folder_id = $4, alt = $5, updated_at = $6
		WHERE id = $1 AND space_id = $2 AND deleted_at IS NULL`,
		a.ID, a.SpaceID, a.Filename, a.FolderID, alt, a.UpdatedAt)
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *AssetRepo) SoftDelete(ctx context.Context, a asset.Asset) error {
	tag, err := r.tm.DB(ctx).Exec(ctx, `
		UPDATE assets SET deleted_at = $3
		WHERE id = $1 AND space_id = $2 AND deleted_at IS NULL`,
		a.ID, a.SpaceID, a.DeletedAt)
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

const assetColumns = `id, space_id, folder_id, filename, content_type, size_bytes,
	width, height, alt, created_at, updated_at`

func scanAsset(row interface{ Scan(...any) error }) (asset.Asset, error) {
	var a asset.Asset
	var alt []byte
	if err := row.Scan(&a.ID, &a.SpaceID, &a.FolderID, &a.Filename, &a.ContentType, &a.SizeBytes,
		&a.Width, &a.Height, &alt, &a.CreatedAt, &a.UpdatedAt); err != nil {
		return asset.Asset{}, mapError(err)
	}
	if len(alt) > 0 {
		if err := json.Unmarshal(alt, &a.Alt); err != nil {
			return asset.Asset{}, fmt.Errorf("postgres: decode alt: %w", err)
		}
	}
	return a, nil
}

func (r *AssetRepo) Get(ctx context.Context, spaceID, id string) (asset.Asset, error) {
	row := r.tm.DB(ctx).QueryRow(ctx, `
		SELECT `+assetColumns+` FROM assets
		WHERE id = $1 AND space_id = $2 AND deleted_at IS NULL`, id, spaceID)
	return scanAsset(row)
}

// GetForDelivery is the single lookup behind BOTH raw and transformed
// public delivery (A15): by id only (public endpoint carries no space),
// never returning soft-deleted rows.
func (r *AssetRepo) GetForDelivery(ctx context.Context, id string) (asset.Asset, error) {
	row := r.tm.DB(ctx).QueryRow(ctx, `
		SELECT `+assetColumns+` FROM assets
		WHERE id = $1 AND deleted_at IS NULL`, id)
	return scanAsset(row)
}

func (r *AssetRepo) List(ctx context.Context, q appasset.ListQuery) ([]asset.Asset, int, error) {
	where := `space_id = $1 AND deleted_at IS NULL`
	args := []any{q.SpaceID}
	if q.RootsOnly {
		where += ` AND folder_id IS NULL`
	} else if q.FolderID != nil {
		args = append(args, *q.FolderID)
		where += fmt.Sprintf(` AND folder_id = $%d`, len(args))
	}
	if q.ContentTypePrefix != "" {
		args = append(args, escapeLike(q.ContentTypePrefix)+"%")
		where += fmt.Sprintf(` AND content_type LIKE $%d`, len(args))
	}
	if q.Search != "" {
		args = append(args, "%"+escapeLike(q.Search)+"%")
		where += fmt.Sprintf(` AND filename ILIKE $%d`, len(args))
	}
	var total int
	if err := r.tm.DB(ctx).QueryRow(ctx, `SELECT count(*) FROM assets WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, mapError(err)
	}
	args = append(args, q.PerPage, (q.Page-1)*q.PerPage)
	rows, err := r.tm.DB(ctx).Query(ctx, `
		SELECT `+assetColumns+` FROM assets WHERE `+where+`
		ORDER BY created_at DESC, id
		LIMIT $`+fmt.Sprint(len(args)-1)+` OFFSET $`+fmt.Sprint(len(args)), args...)
	if err != nil {
		return nil, 0, mapError(err)
	}
	defer rows.Close()
	var out []asset.Asset
	for rows.Next() {
		a, err := scanAsset(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, a)
	}
	return out, total, rows.Err()
}

// ExistAll reports which of the given asset ids are NOT present (or
// deleted, or cross-space) — one constant-shape query, no oracle (A17).
func (r *AssetRepo) ExistAll(ctx context.Context, spaceID string, ids []string) (missing []string, err error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := r.tm.DB(ctx).Query(ctx, `
		SELECT id FROM assets
		WHERE id = ANY($1) AND space_id = $2 AND deleted_at IS NULL`, ids, spaceID)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	found := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, mapError(err)
		}
		found[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, mapError(err)
	}
	for _, id := range ids {
		if !found[id] {
			missing = append(missing, id)
		}
	}
	return missing, nil
}
