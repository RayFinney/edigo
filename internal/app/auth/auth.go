// Package auth resolves bearer tokens into an authorization context.
// Real user/RBAC auth replaces this behind the same boundary later.
package auth

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"

	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/token"
)

// TokenStore looks a token up by its hex SHA-256 hash.
type TokenStore interface {
	FindByHash(ctx context.Context, hash string) (token.APIToken, error)
}

type Auth struct {
	IsRoot        bool
	TokenID       string
	SpaceID       string
	Grade         token.Grade
	PublishedOnly bool
}

// CanManage reports whether the principal may write in the given space.
func (a Auth) CanManage(spaceID string) bool {
	return a.IsRoot || (a.Grade == token.GradeManagement && a.SpaceID == spaceID)
}

type Service struct {
	store TokenStore
	// Comparing SHA-256 digests (not raw strings) keeps the comparison
	// constant-time and avoids leaking the configured token's length.
	rootHash [sha256.Size]byte
}

func NewService(store TokenStore, rootToken string) *Service {
	return &Service{store: store, rootHash: sha256.Sum256([]byte(rootToken))}
}

// Authenticate resolves a raw bearer value. Unknown tokens yield
// domain.ErrUnauthorized.
func (s *Service) Authenticate(ctx context.Context, bearer string) (Auth, error) {
	if bearer == "" {
		return Auth{}, domain.ErrUnauthorized
	}
	presented := sha256.Sum256([]byte(bearer))
	if subtle.ConstantTimeCompare(presented[:], s.rootHash[:]) == 1 {
		return Auth{IsRoot: true}, nil
	}
	t, err := s.store.FindByHash(ctx, token.HashToken(bearer))
	if err != nil {
		return Auth{}, domain.ErrUnauthorized
	}
	return Auth{TokenID: t.ID, SpaceID: t.SpaceID, Grade: t.Grade, PublishedOnly: t.PublishedOnly}, nil
}
