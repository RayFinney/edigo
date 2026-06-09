// Package token implements the API-token use cases. There are deliberately
// no token domain events: nothing token-related may enter the outbox.
package token

import (
	"context"
	"io"

	"github.com/sunzinet/edigo/internal/app"
	"github.com/sunzinet/edigo/internal/domain/token"
)

type Repo interface {
	Insert(ctx context.Context, t token.APIToken) error
	// Delete returns domain.ErrNotFound when the token does not exist in
	// the given space.
	Delete(ctx context.Context, spaceID, id string) error
	List(ctx context.Context, spaceID string) ([]token.APIToken, error)
}

type SpaceChecker interface {
	// Exists returns domain.ErrNotFound when the space does not exist.
	Exists(ctx context.Context, spaceID string) error
}

type Service struct {
	repo   Repo
	spaces SpaceChecker
	tx     app.Tx
	clock  app.Clock
	ids    app.IDGenerator
	hooks  app.HookRegistry
	rand   io.Reader // crypto/rand.Reader in production
}

func NewService(repo Repo, spaces SpaceChecker, tx app.Tx, clock app.Clock, ids app.IDGenerator, hooks app.HookRegistry, rand io.Reader) *Service {
	return &Service{repo: repo, spaces: spaces, tx: tx, clock: clock, ids: ids, hooks: hooks, rand: rand}
}

type CreateCmd struct {
	SpaceID       string
	Name          string
	Grade         token.Grade
	PublishedOnly bool
}

// Create returns the stored token and the raw value. The raw value exists
// only in this return path — it is never persisted, logged, or emitted.
func (s *Service) Create(ctx context.Context, cmd CreateCmd) (token.APIToken, string, error) {
	mutated, err := s.hooks.RunBefore(ctx, app.HookTokenCreate, cmd)
	if err != nil {
		return token.APIToken{}, "", err
	}
	cmd = mutated.(CreateCmd)

	raw, hash, err := token.Generate(s.rand)
	if err != nil {
		return token.APIToken{}, "", err
	}
	t := token.APIToken{
		ID:            s.ids.NewID(),
		SpaceID:       cmd.SpaceID,
		Name:          cmd.Name,
		Hash:          hash,
		Grade:         cmd.Grade,
		PublishedOnly: cmd.PublishedOnly,
		CreatedAt:     s.clock.Now(),
	}
	if err := t.Validate(); err != nil {
		return token.APIToken{}, "", err
	}
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.spaces.Exists(ctx, cmd.SpaceID); err != nil {
			return err
		}
		return s.repo.Insert(ctx, t)
	})
	if err != nil {
		return token.APIToken{}, "", err
	}
	after := t
	after.Hash = "" // observers never see the hash
	s.hooks.RunAfter(ctx, app.HookTokenCreate, after)
	return t, raw, nil
}

// RevokeCmd is what Before token.revoke hooks receive.
type RevokeCmd struct {
	SpaceID string
	ID      string
}

func (s *Service) Revoke(ctx context.Context, spaceID, id string) error {
	mutated, err := s.hooks.RunBefore(ctx, app.HookTokenRevoke, RevokeCmd{SpaceID: spaceID, ID: id})
	if err != nil {
		return err
	}
	cmd := mutated.(RevokeCmd)
	if err := s.repo.Delete(ctx, cmd.SpaceID, cmd.ID); err != nil {
		return err
	}
	s.hooks.RunAfter(ctx, app.HookTokenRevoke, cmd)
	return nil
}

func (s *Service) List(ctx context.Context, spaceID string) ([]token.APIToken, error) {
	ts, err := s.repo.List(ctx, spaceID)
	if err != nil {
		return nil, err
	}
	for i := range ts {
		ts[i].Hash = "" // hashes never leave the app layer via List
	}
	return ts, nil
}
