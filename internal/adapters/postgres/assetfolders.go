package postgres

import (
	"context"

	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/asset"
)

type AssetFolderRepo struct {
	tm *TxManager
}

func NewAssetFolderRepo(tm *TxManager) *AssetFolderRepo { return &AssetFolderRepo{tm: tm} }

func (r *AssetFolderRepo) Insert(ctx context.Context, f asset.Folder) error {
	_, err := r.tm.DB(ctx).Exec(ctx, `
		INSERT INTO asset_folders (id, space_id, parent_id, name, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		f.ID, f.SpaceID, f.ParentID, f.Name, f.CreatedAt, f.UpdatedAt)
	return mapError(err)
}

func (r *AssetFolderRepo) Update(ctx context.Context, f asset.Folder) error {
	tag, err := r.tm.DB(ctx).Exec(ctx, `
		UPDATE asset_folders SET name = $3, parent_id = $4, updated_at = $5
		WHERE id = $1 AND space_id = $2`,
		f.ID, f.SpaceID, f.Name, f.ParentID, f.UpdatedAt)
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *AssetFolderRepo) Delete(ctx context.Context, spaceID, id string) error {
	tag, err := r.tm.DB(ctx).Exec(ctx,
		`DELETE FROM asset_folders WHERE id = $1 AND space_id = $2`, id, spaceID)
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *AssetFolderRepo) Get(ctx context.Context, spaceID, id string) (asset.Folder, error) {
	var f asset.Folder
	err := r.tm.DB(ctx).QueryRow(ctx, `
		SELECT id, space_id, parent_id, name, created_at, updated_at
		FROM asset_folders WHERE id = $1 AND space_id = $2`, id, spaceID).
		Scan(&f.ID, &f.SpaceID, &f.ParentID, &f.Name, &f.CreatedAt, &f.UpdatedAt)
	if err != nil {
		return asset.Folder{}, mapError(err)
	}
	return f, nil
}

func (r *AssetFolderRepo) List(ctx context.Context, spaceID string) ([]asset.Folder, error) {
	rows, err := r.tm.DB(ctx).Query(ctx, `
		SELECT id, space_id, parent_id, name, created_at, updated_at
		FROM asset_folders WHERE space_id = $1 ORDER BY name`, spaceID)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	var out []asset.Folder
	for rows.Next() {
		var f asset.Folder
		if err := rows.Scan(&f.ID, &f.SpaceID, &f.ParentID, &f.Name, &f.CreatedAt, &f.UpdatedAt); err != nil {
			return nil, mapError(err)
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (r *AssetFolderRepo) CountChildren(ctx context.Context, spaceID, id string) (int, error) {
	var n int
	err := r.tm.DB(ctx).QueryRow(ctx, `
		SELECT count(*) FROM asset_folders WHERE space_id = $1 AND parent_id = $2`,
		spaceID, id).Scan(&n)
	if err != nil {
		return 0, mapError(err)
	}
	return n, nil
}

func (r *AssetFolderRepo) CountAssets(ctx context.Context, spaceID, id string) (int, error) {
	var n int
	err := r.tm.DB(ctx).QueryRow(ctx, `
		SELECT count(*) FROM assets
		WHERE space_id = $1 AND folder_id = $2 AND deleted_at IS NULL`,
		spaceID, id).Scan(&n)
	if err != nil {
		return 0, mapError(err)
	}
	return n, nil
}
