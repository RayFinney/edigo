// Package space implements the Space use cases.
package space

import (
	"context"

	"github.com/sunzinet/edigo/internal/app"
	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/event"
	"github.com/sunzinet/edigo/internal/domain/space"
)

type Repo interface {
	Insert(ctx context.Context, s space.Space) error
	Update(ctx context.Context, s space.Space) error
	Delete(ctx context.Context, id string) error
	Get(ctx context.Context, id string) (space.Space, error)
	List(ctx context.Context) ([]space.Space, error)
	ListForUser(ctx context.Context, userID string) ([]space.Space, error)
	// CountContent reports content types + stories in the space; deleting a
	// non-empty space is forbidden.
	CountContent(ctx context.Context, id string) (int, error)
}

type Service struct {
	repo   Repo
	tx     app.Tx
	clock  app.Clock
	ids    app.IDGenerator
	outbox app.OutboxAppender
	hooks  app.HookRegistry
}

func NewService(repo Repo, tx app.Tx, clock app.Clock, ids app.IDGenerator, outbox app.OutboxAppender, hooks app.HookRegistry) *Service {
	return &Service{repo: repo, tx: tx, clock: clock, ids: ids, outbox: outbox, hooks: hooks}
}

type CreateCmd struct {
	Name            string
	Slug            string
	DefaultLanguage string
	Languages       []string
}

func (s *Service) Create(ctx context.Context, cmd CreateCmd) (space.Space, error) {
	// Canonical use-case shape: Before hooks (mutate/veto) → validate →
	// tx(write + outbox) → After observers. Validation always runs after
	// the hook chain so mutated commands cannot bypass it.
	mutated, err := s.hooks.RunBefore(ctx, app.HookSpaceCreate, cmd)
	if err != nil {
		return space.Space{}, err
	}
	cmd = mutated.(CreateCmd)

	now := s.clock.Now()
	sp := space.Space{
		ID:              s.ids.NewID(),
		Name:            cmd.Name,
		Slug:            cmd.Slug,
		DefaultLanguage: cmd.DefaultLanguage,
		Languages:       cmd.Languages,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if err := sp.Validate(); err != nil {
		return space.Space{}, err
	}
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.repo.Insert(ctx, sp); err != nil {
			return err
		}
		return s.outbox.Append(ctx, event.SpaceCreated{Space: sp.ID, Slug: sp.Slug})
	})
	if err != nil {
		return space.Space{}, err
	}
	s.hooks.RunAfter(ctx, app.HookSpaceCreate, sp)
	return sp, nil
}

type UpdateCmd struct {
	ID              string
	Name            string
	DefaultLanguage string
	Languages       []string
	PreviewTargets  []space.PreviewTarget
}

func (s *Service) Update(ctx context.Context, cmd UpdateCmd) (space.Space, error) {
	mutated, err := s.hooks.RunBefore(ctx, app.HookSpaceUpdate, cmd)
	if err != nil {
		return space.Space{}, err
	}
	cmd = mutated.(UpdateCmd)

	var sp space.Space
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		sp, err = s.repo.Get(ctx, cmd.ID)
		if err != nil {
			return err
		}
		sp.Name = cmd.Name
		sp.DefaultLanguage = cmd.DefaultLanguage
		sp.Languages = cmd.Languages
		sp.PreviewTargets = cmd.PreviewTargets
		sp.UpdatedAt = s.clock.Now()
		if err := sp.Validate(); err != nil {
			return err
		}
		if err := s.repo.Update(ctx, sp); err != nil {
			return err
		}
		return s.outbox.Append(ctx, event.SpaceUpdated{Space: sp.ID, Slug: sp.Slug})
	})
	if err != nil {
		return space.Space{}, err
	}
	s.hooks.RunAfter(ctx, app.HookSpaceUpdate, sp)
	return sp, nil
}

func (s *Service) Delete(ctx context.Context, id string) error {
	mutated, err := s.hooks.RunBefore(ctx, app.HookSpaceDelete, id)
	if err != nil {
		return err
	}
	id = mutated.(string)

	var sp space.Space
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		sp, err = s.repo.Get(ctx, id)
		if err != nil {
			return err
		}
		// Emptiness check and delete share the transaction; FKs with
		// ON DELETE RESTRICT on content tables are the backstop.
		n, err := s.repo.CountContent(ctx, id)
		if err != nil {
			return err
		}
		if n > 0 {
			return domain.ErrConflict
		}
		if err := s.repo.Delete(ctx, id); err != nil {
			return err
		}
		return s.outbox.Append(ctx, event.SpaceDeleted{Space: sp.ID, Slug: sp.Slug})
	})
	if err != nil {
		return err
	}
	s.hooks.RunAfter(ctx, app.HookSpaceDelete, sp)
	return nil
}

func (s *Service) Get(ctx context.Context, id string) (space.Space, error) {
	return s.repo.Get(ctx, id)
}

func (s *Service) List(ctx context.Context) ([]space.Space, error) {
	return s.repo.List(ctx)
}

func (s *Service) ListForUser(ctx context.Context, userID string) ([]space.Space, error) {
	return s.repo.ListForUser(ctx, userID)
}
