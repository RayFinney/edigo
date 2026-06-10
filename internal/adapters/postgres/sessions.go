package postgres

import (
	"context"

	appsession "github.com/sunzinet/edigo/internal/app/session"
	"github.com/sunzinet/edigo/internal/domain/user"
)

type SessionRepo struct {
	tm *TxManager
}

func NewSessionRepo(tm *TxManager) *SessionRepo { return &SessionRepo{tm: tm} }

func (r *SessionRepo) Insert(ctx context.Context, s appsession.Session) error {
	_, err := r.tm.DB(ctx).Exec(ctx, `
		INSERT INTO sessions (id, user_id, token_hash, csrf_token, created_at, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		s.ID, s.UserID, s.TokenHash, s.CSRFToken, s.CreatedAt, s.ExpiresAt)
	return mapError(err)
}

func (r *SessionRepo) Delete(ctx context.Context, id string) error {
	_, err := r.tm.DB(ctx).Exec(ctx, `DELETE FROM sessions WHERE id = $1`, id)
	return mapError(err)
}

func (r *SessionRepo) DeleteAllForUser(ctx context.Context, userID, exceptID string) error {
	_, err := r.tm.DB(ctx).Exec(ctx,
		`DELETE FROM sessions WHERE user_id = $1 AND id <> $2`, userID, exceptID)
	return mapError(err)
}

// GetByTokenHash joins the user row so privilege changes apply on the very
// next request (U17).
func (r *SessionRepo) GetByTokenHash(ctx context.Context, hash string) (appsession.Session, user.User, error) {
	var s appsession.Session
	var u user.User
	err := r.tm.DB(ctx).QueryRow(ctx, `
		SELECT s.id, s.user_id, s.token_hash, s.csrf_token, s.created_at, s.expires_at,
		       u.id, u.email, u.name, u.password_hash, u.is_admin, u.disabled_at, u.created_at, u.updated_at
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1`, hash).
		Scan(&s.ID, &s.UserID, &s.TokenHash, &s.CSRFToken, &s.CreatedAt, &s.ExpiresAt,
			&u.ID, &u.Email, &u.Name, &u.PasswordHash, &u.IsAdmin, &u.DisabledAt, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		return appsession.Session{}, user.User{}, mapError(err)
	}
	return s, u, nil
}
