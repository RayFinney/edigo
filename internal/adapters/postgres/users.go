package postgres

import (
	"context"

	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/user"
)

type UserRepo struct {
	tm *TxManager
}

func NewUserRepo(tm *TxManager) *UserRepo { return &UserRepo{tm: tm} }

const userColumns = `id, email, name, password_hash, is_admin, disabled_at, created_at, updated_at`

func scanUser(row interface{ Scan(...any) error }) (user.User, error) {
	var u user.User
	if err := row.Scan(&u.ID, &u.Email, &u.Name, &u.PasswordHash, &u.IsAdmin, &u.DisabledAt, &u.CreatedAt, &u.UpdatedAt); err != nil {
		return user.User{}, mapError(err)
	}
	return u, nil
}

func (r *UserRepo) Insert(ctx context.Context, u user.User) error {
	_, err := r.tm.DB(ctx).Exec(ctx, `
		INSERT INTO users (id, email, name, password_hash, is_admin, disabled_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		u.ID, u.Email, u.Name, u.PasswordHash, u.IsAdmin, u.DisabledAt, u.CreatedAt, u.UpdatedAt)
	return mapError(err)
}

func (r *UserRepo) Update(ctx context.Context, u user.User) error {
	tag, err := r.tm.DB(ctx).Exec(ctx, `
		UPDATE users SET email = $2, name = $3, is_admin = $4, disabled_at = $5, updated_at = $6
		WHERE id = $1`,
		u.ID, u.Email, u.Name, u.IsAdmin, u.DisabledAt, u.UpdatedAt)
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *UserRepo) UpdatePassword(ctx context.Context, id, hash string) error {
	tag, err := r.tm.DB(ctx).Exec(ctx,
		`UPDATE users SET password_hash = $2, updated_at = now() WHERE id = $1`, id, hash)
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *UserRepo) Delete(ctx context.Context, id string) error {
	tag, err := r.tm.DB(ctx).Exec(ctx, `DELETE FROM users WHERE id = $1`, id)
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *UserRepo) Get(ctx context.Context, id string) (user.User, error) {
	return scanUser(r.tm.DB(ctx).QueryRow(ctx,
		`SELECT `+userColumns+` FROM users WHERE id = $1`, id))
}

func (r *UserRepo) GetByEmail(ctx context.Context, email string) (user.User, error) {
	return scanUser(r.tm.DB(ctx).QueryRow(ctx,
		`SELECT `+userColumns+` FROM users WHERE lower(email) = lower($1)`, email))
}

// Exists backs the membership user check.
func (r *UserRepo) Exists(ctx context.Context, id string) error {
	var one int
	return mapError(r.tm.DB(ctx).QueryRow(ctx, `SELECT 1 FROM users WHERE id = $1`, id).Scan(&one))
}

func (r *UserRepo) List(ctx context.Context, page, perPage int) ([]user.User, int, error) {
	var total int
	if err := r.tm.DB(ctx).QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&total); err != nil {
		return nil, 0, mapError(err)
	}
	rows, err := r.tm.DB(ctx).Query(ctx, `
		SELECT `+userColumns+` FROM users ORDER BY email LIMIT $1 OFFSET $2`,
		perPage, (page-1)*perPage)
	if err != nil {
		return nil, 0, mapError(err)
	}
	defer rows.Close()
	var out []user.User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, u)
	}
	return out, total, rows.Err()
}
