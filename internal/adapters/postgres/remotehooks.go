package postgres

import (
	"context"

	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/webhook"
)

type RemoteHookRepo struct {
	tm *TxManager
}

func NewRemoteHookRepo(tm *TxManager) *RemoteHookRepo { return &RemoteHookRepo{tm: tm} }

const remoteHookColumns = `id, space_id, hook_point, url, secret, timeout_ms, failure_mode, position, disabled, created_at, updated_at`

func scanRemoteHook(row interface{ Scan(...any) error }) (webhook.RemoteHook, error) {
	var h webhook.RemoteHook
	if err := row.Scan(&h.ID, &h.SpaceID, &h.HookPoint, &h.URL, &h.Secret, &h.TimeoutMS, &h.FailureMode, &h.Position, &h.Disabled, &h.CreatedAt, &h.UpdatedAt); err != nil {
		return webhook.RemoteHook{}, mapError(err)
	}
	return h, nil
}

func (r *RemoteHookRepo) Insert(ctx context.Context, h webhook.RemoteHook) error {
	_, err := r.tm.DB(ctx).Exec(ctx, `
		INSERT INTO remote_hooks (id, space_id, hook_point, url, secret, timeout_ms, failure_mode, position, disabled, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		h.ID, h.SpaceID, h.HookPoint, h.URL, h.Secret, h.TimeoutMS, h.FailureMode, h.Position, h.Disabled, h.CreatedAt, h.UpdatedAt)
	return mapError(err)
}

func (r *RemoteHookRepo) Update(ctx context.Context, h webhook.RemoteHook) error {
	tag, err := r.tm.DB(ctx).Exec(ctx, `
		UPDATE remote_hooks SET hook_point = $3, url = $4, secret = $5, timeout_ms = $6, failure_mode = $7, position = $8, disabled = $9, updated_at = $10
		WHERE id = $1 AND space_id = $2`,
		h.ID, h.SpaceID, h.HookPoint, h.URL, h.Secret, h.TimeoutMS, h.FailureMode, h.Position, h.Disabled, h.UpdatedAt)
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *RemoteHookRepo) Delete(ctx context.Context, spaceID, id string) error {
	tag, err := r.tm.DB(ctx).Exec(ctx,
		`DELETE FROM remote_hooks WHERE id = $1 AND space_id = $2`, id, spaceID)
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *RemoteHookRepo) Get(ctx context.Context, spaceID, id string) (webhook.RemoteHook, error) {
	return scanRemoteHook(r.tm.DB(ctx).QueryRow(ctx,
		`SELECT `+remoteHookColumns+` FROM remote_hooks WHERE id = $1 AND space_id = $2`, id, spaceID))
}

func (r *RemoteHookRepo) List(ctx context.Context, spaceID string) ([]webhook.RemoteHook, error) {
	return r.listWhere(ctx, `space_id = $1 ORDER BY hook_point, position`, spaceID)
}

// ListEnabled backs the dispatcher: enabled hooks for a point, in order.
func (r *RemoteHookRepo) ListEnabled(ctx context.Context, spaceID, hookPoint string) ([]webhook.RemoteHook, error) {
	return r.listWhere(ctx, `space_id = $1 AND hook_point = $2 AND disabled = false ORDER BY position, created_at`, spaceID, hookPoint)
}

func (r *RemoteHookRepo) listWhere(ctx context.Context, where string, args ...any) ([]webhook.RemoteHook, error) {
	rows, err := r.tm.DB(ctx).Query(ctx, `SELECT `+remoteHookColumns+` FROM remote_hooks WHERE `+where, args...)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	var out []webhook.RemoteHook
	for rows.Next() {
		h, err := scanRemoteHook(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func (r *RemoteHookRepo) CountEnabled(ctx context.Context, spaceID, hookPoint string) (int, error) {
	var n int
	err := r.tm.DB(ctx).QueryRow(ctx, `
		SELECT count(*) FROM remote_hooks
		WHERE space_id = $1 AND hook_point = $2 AND disabled = false`, spaceID, hookPoint).Scan(&n)
	if err != nil {
		return 0, mapError(err)
	}
	return n, nil
}
