package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/rbac"
)

type RoleRepo struct {
	tm *TxManager
}

func NewRoleRepo(tm *TxManager) *RoleRepo { return &RoleRepo{tm: tm} }

type ruleJSON struct {
	Actions      []string `json:"actions"`
	PathPrefix   string   `json:"path_prefix,omitempty"`
	ContentTypes []string `json:"content_types,omitempty"`
}

func marshalRules(rules []rbac.Rule) ([]byte, error) {
	out := make([]ruleJSON, len(rules))
	for i, r := range rules {
		actions := make([]string, len(r.Actions))
		for j, a := range r.Actions {
			actions[j] = string(a)
		}
		out[i] = ruleJSON{Actions: actions, PathPrefix: r.PathPrefix, ContentTypes: r.ContentTypes}
	}
	return json.Marshal(out)
}

func unmarshalRules(b []byte) ([]rbac.Rule, error) {
	var raw []ruleJSON
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, fmt.Errorf("postgres: decode rules: %w", err)
	}
	out := make([]rbac.Rule, len(raw))
	for i, r := range raw {
		actions := make([]rbac.Action, len(r.Actions))
		for j, a := range r.Actions {
			actions[j] = rbac.Action(a)
		}
		out[i] = rbac.Rule{Actions: actions, PathPrefix: r.PathPrefix, ContentTypes: r.ContentTypes}
	}
	return out, nil
}

func (r *RoleRepo) Insert(ctx context.Context, role rbac.Role) error {
	rules, err := marshalRules(role.Rules)
	if err != nil {
		return err
	}
	_, err = r.tm.DB(ctx).Exec(ctx, `
		INSERT INTO roles (id, space_id, name, rules, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		role.ID, role.SpaceID, role.Name, rules, role.CreatedAt, role.UpdatedAt)
	return mapError(err)
}

func (r *RoleRepo) Update(ctx context.Context, role rbac.Role) error {
	rules, err := marshalRules(role.Rules)
	if err != nil {
		return err
	}
	tag, err := r.tm.DB(ctx).Exec(ctx, `
		UPDATE roles SET name = $3, rules = $4, updated_at = $5
		WHERE id = $1 AND space_id = $2`,
		role.ID, role.SpaceID, role.Name, rules, role.UpdatedAt)
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *RoleRepo) Delete(ctx context.Context, spaceID, id string) error {
	tag, err := r.tm.DB(ctx).Exec(ctx,
		`DELETE FROM roles WHERE id = $1 AND space_id = $2`, id, spaceID)
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func scanRole(row interface{ Scan(...any) error }) (rbac.Role, error) {
	var role rbac.Role
	var rules []byte
	if err := row.Scan(&role.ID, &role.SpaceID, &role.Name, &rules, &role.CreatedAt, &role.UpdatedAt); err != nil {
		return rbac.Role{}, mapError(err)
	}
	parsed, err := unmarshalRules(rules)
	if err != nil {
		return rbac.Role{}, err
	}
	role.Rules = parsed
	return role, nil
}

func (r *RoleRepo) Get(ctx context.Context, spaceID, id string) (rbac.Role, error) {
	return scanRole(r.tm.DB(ctx).QueryRow(ctx, `
		SELECT id, space_id, name, rules, created_at, updated_at
		FROM roles WHERE id = $1 AND space_id = $2`, id, spaceID))
}

func (r *RoleRepo) List(ctx context.Context, spaceID string) ([]rbac.Role, error) {
	rows, err := r.tm.DB(ctx).Query(ctx, `
		SELECT id, space_id, name, rules, created_at, updated_at
		FROM roles WHERE space_id = $1 ORDER BY name`, spaceID)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	var out []rbac.Role
	for rows.Next() {
		role, err := scanRole(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, role)
	}
	return out, rows.Err()
}

func (r *RoleRepo) CountMemberships(ctx context.Context, spaceID, roleID string) (int, error) {
	var n int
	err := r.tm.DB(ctx).QueryRow(ctx, `
		SELECT count(*) FROM memberships WHERE space_id = $1 AND role_id = $2`,
		spaceID, roleID).Scan(&n)
	if err != nil {
		return 0, mapError(err)
	}
	return n, nil
}
