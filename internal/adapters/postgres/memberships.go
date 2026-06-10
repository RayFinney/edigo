package postgres

import (
	"context"

	apprbac "github.com/sunzinet/edigo/internal/app/rbac"
	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/rbac"
)

type MembershipRepo struct {
	tm *TxManager
}

func NewMembershipRepo(tm *TxManager) *MembershipRepo { return &MembershipRepo{tm: tm} }

func (r *MembershipRepo) Insert(ctx context.Context, m apprbac.Membership) error {
	_, err := r.tm.DB(ctx).Exec(ctx, `
		INSERT INTO memberships (id, user_id, space_id, role_id, created_at)
		VALUES ($1, $2, $3, $4, $5)`,
		m.ID, m.UserID, m.SpaceID, m.RoleID, m.CreatedAt)
	return mapError(err)
}

func (r *MembershipRepo) Delete(ctx context.Context, spaceID, id string) error {
	tag, err := r.tm.DB(ctx).Exec(ctx,
		`DELETE FROM memberships WHERE id = $1 AND space_id = $2`, id, spaceID)
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *MembershipRepo) ListBySpace(ctx context.Context, spaceID string) ([]apprbac.Membership, error) {
	rows, err := r.tm.DB(ctx).Query(ctx, `
		SELECT m.id, m.space_id, m.user_id, m.role_id, m.created_at, u.email, u.name, r.name
		FROM memberships m
		JOIN users u ON u.id = m.user_id
		JOIN roles r ON r.id = m.role_id
		WHERE m.space_id = $1 ORDER BY u.email`, spaceID)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	var out []apprbac.Membership
	for rows.Next() {
		var m apprbac.Membership
		if err := rows.Scan(&m.ID, &m.SpaceID, &m.UserID, &m.RoleID, &m.CreatedAt, &m.UserEmail, &m.UserName, &m.RoleName); err != nil {
			return nil, mapError(err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// GetRoleForUser resolves the user's role in a space — the guard's one
// query per request. ErrNotFound = no membership.
func (r *MembershipRepo) GetRoleForUser(ctx context.Context, spaceID, userID string) (rbac.Role, error) {
	return scanRole(r.tm.DB(ctx).QueryRow(ctx, `
		SELECT r.id, r.space_id, r.name, r.rules, r.created_at, r.updated_at
		FROM memberships m
		JOIN roles r ON r.id = m.role_id
		WHERE m.space_id = $1 AND m.user_id = $2`, spaceID, userID))
}

// ListForUser backs GET /auth/me.
func (r *MembershipRepo) ListForUser(ctx context.Context, userID string) ([]apprbac.Membership, error) {
	rows, err := r.tm.DB(ctx).Query(ctx, `
		SELECT m.id, m.space_id, m.user_id, m.role_id, m.created_at, '', '', r.name
		FROM memberships m
		JOIN roles r ON r.id = m.role_id
		WHERE m.user_id = $1`, userID)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	var out []apprbac.Membership
	for rows.Next() {
		var m apprbac.Membership
		if err := rows.Scan(&m.ID, &m.SpaceID, &m.UserID, &m.RoleID, &m.CreatedAt, &m.UserEmail, &m.UserName, &m.RoleName); err != nil {
			return nil, mapError(err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
